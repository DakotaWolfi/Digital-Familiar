package familiar

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// A paired phone long-polls with an authenticated TLS connection. Only the
// familiar protocol dispatcher can receive a call. No arbitrary sockets are exposed.
type reverseRequest struct {
	ID, Path, Proof string
	Body            json.RawMessage
}
type reverseReply struct {
	ID     string
	Result reply
}
type returnCall struct {
	request reverseRequest
	done    chan reply
	peer    string
	ctx     context.Context
}
type pollBody struct {
	Card     Peer
	Previous *reverseReply
}

func (h *Host) queue(peer string) chan *returnCall {
	b := &h.routes
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.waiters == nil {
		b.waiters = map[string]chan *returnCall{}
		b.pending = map[string]*returnCall{}
	}
	if b.waiters[peer] == nil {
		b.waiters[peer] = make(chan *returnCall)
	}
	return b.waiters[peer]
}
func (h *Host) receivePoll(ctx context.Context, from string, b []byte) (any, error) {
	var v pollBody
	if json.Unmarshal(b, &v) != nil || v.Card.ID != from {
		return nil, errors.New("invalid return connection")
	}
	if _, e := h.peer(from); e != nil {
		if e = h.rememberPeer(v.Card); e != nil {
			return nil, e
		}
	}
	q := h.queue(from)
	h.routes.change(from, func(c *peerContact) { c.Callback = now() })
	if a := v.Previous; a != nil {
		h.routes.mu.Lock()
		call := h.routes.pending[a.ID]
		h.routes.mu.Unlock()
		if call != nil && call.peer == from {
			select {
			case call.done <- a.Result:
			default:
			}
		}
	}
	timer := time.NewTimer(8 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return nil, nil
		case c := <-q:
			if c.ctx.Err() == nil {
				return c.request, nil
			}
		}
	}
}
func (h *Host) reverse(ctx context.Context, p Peer, path string, in, out any) error {
	body, e := json.Marshal(in)
	if e != nil || len(body) > maxWire {
		return errors.New("invalid return request")
	}
	var key string
	h.DB.view(func(d *Durable) { key = d.RealmKey })
	req := reverseRequest{id(), path, "", body}
	req.Proof = signature(key, "callback/"+req.ID+"/"+path, h.ID, p.ID, body)
	c := &returnCall{req, make(chan reply, 1), p.ID, ctx}
	q := h.queue(p.ID)
	h.routes.mu.Lock()
	h.routes.pending[req.ID] = c
	h.routes.mu.Unlock()
	defer func() { h.routes.mu.Lock(); delete(h.routes.pending, req.ID); h.routes.mu.Unlock() }()
	select {
	case q <- c:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case a := <-c.done:
		if a.Error != "" {
			return errors.New(a.Error)
		}
		if out != nil {
			return json.Unmarshal(a.Data, out)
		}
		return nil
	}
}
func (h *Host) returnWorker(ctx context.Context, p Peer) {
	var last *reverseReply
	for ctx.Err() == nil {
		var req *reverseRequest
		_, e := h.direct(ctx, p, "poll", pollBody{h.Card(), last}, &req)
		if e != nil {
			return
		}
		last = nil
		if req == nil {
			continue
		}
		var key string
		h.DB.view(func(d *Durable) { key = d.RealmKey })
		ok := secureEqual(req.Proof, signature(key, "callback/"+req.ID+"/"+req.Path, p.ID, h.ID, req.Body))
		if !ok || req.Path == "join" || req.Path == "poll" {
			return
		}
		result, e := h.dispatch(ctx, p.ID, req.Path, req.Body)
		reply := reply{}
		if e != nil {
			reply.Error = e.Error()
		} else {
			reply.Data, _ = json.Marshal(result)
		}
		last = &reverseReply{req.ID, reply}
	}
}
func (h *Host) maintainRoutes() {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-ticker.C:
		}
		for _, peer := range h.peers() {
			p := peer
			if _, busy := h.activeJobs.LoadOrStore("route/"+p.ID, true); busy {
				continue
			}
			h.goRun(func() {
				defer h.activeJobs.Delete("route/" + p.ID)
				ctx, stop := context.WithTimeout(h.ctx, 3*time.Second)
				var s Summary
				_, e := h.direct(ctx, p, "status", nil, &s)
				stop()
				if e == nil && s.Host.ID == p.ID && s.Protocol == Protocol {
					_ = h.learnDeletions(s.Deletions)
					_ = h.learnRetirements(s.HostRevocations)
					if !h.revokedPeer(p.ID) {
						s.Host.Address = p.Address
						_ = h.rememberPeer(s.Host)
						h.rememberIdentity(s)
					}
				}
				if e != nil || !s.ReturnPath || s.Host.ID != p.ID || h.revokedPeer(p.ID) {
					return
				}
				// Two pending reads allow a nested status request while handling an owner workflow.
				done := make(chan struct{})
				go func() { h.returnWorker(h.ctx, p); close(done) }()
				h.returnWorker(h.ctx, p)
				<-done
			})
		}
	}
}
