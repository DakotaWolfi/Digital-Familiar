//go:build linux && !android

package front

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"sort"
	"syscall"
	"time"

	"collar.pet/familiar/internal/familiar"
)

type wlOutput struct {
	global, id, surface, layer, xdg uint32
	info                            familiar.DisplayInfo
	logical                         bool
	pos                             spot
	width, height                   int
	buffers                         []*wlBuffer
	previous                        []image.Rectangle
	items                           []hitItem
}
type wlBuffer struct {
	id   uint32
	data []byte
	busy bool
	old  []image.Rectangle
}
type hitItem struct {
	id    string
	house bool
	box   image.Rectangle
}
type wlDrag struct {
	ID      string
	out     *wlOutput
	gesture pointerGesture
	renew   time.Time
	start   motion
}
type overlay struct {
	wire                                       *wlWire
	dir                                        string
	ep                                         familiar.LocalEndpoint
	ctx                                        context.Context
	prefs                                      companionSettings
	compositor, shm, shell, seat, pointer, xdg uint32
	outputs                                    map[uint32]*wlOutput
	motions                                    map[string]*motion
	summary                                    familiar.Summary
	current                                    *wlOutput
	cursor                                     spot
	lastCursor                                 time.Time
	drag                                       *wlDrag
	menu                                       *overlayMenu
	feedback                                   string
	feedbackUntil                              time.Time
	jobs                                       chan sceneJob
	replies                                    chan string
	topology                                   string
}
type sceneJob struct{ commands []familiar.Command }

func (o *overlay) queue(commands ...familiar.Command) {
	select {
	case o.jobs <- sceneJob{commands}:
	default:
		o.announce("Runtime busy")
	}
}
func (o *overlay) announce(s string) {
	o.feedback = s
	o.feedbackUntil = time.Now().Add(4 * time.Second)
}
func (o *overlay) worker() {
	for {
		select {
		case <-o.ctx.Done():
			return
		case job := <-o.jobs:
			for _, c := range job.commands {
				ctx, done := context.WithTimeout(o.ctx, 4*time.Second)
				var reply string
				var dest any
				if c.Action == "engage" {
					dest = &reply
				}
				e := familiar.Control(ctx, o.ep, c, dest)
				done()
				if e != nil {
					reply = e.Error()
				}
				if reply != "" {
					select {
					case o.replies <- reply:
					case <-o.ctx.Done():
						return
					}
				}
				if e != nil {
					break
				}
			}
		}
	}
}
func waylandCompanion(dir string, ep familiar.LocalEndpoint, p companionSettings) error {
	wire, e := openWayland()
	if e != nil {
		return e
	}
	defer wire.close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	o := &overlay{wire: wire, ctx: ctx, ep: ep, dir: dir, prefs: p, outputs: map[uint32]*wlOutput{}, motions: map[string]*motion{}, jobs: make(chan sceneJob, 24), replies: make(chan string, 12)}
	defer func() {
		for _, v := range o.outputs {
			v.dropBuffers(wire)
		}
	}()
	o.registry()
	if e = wire.roundtrip(); e != nil {
		return e
	}
	if o.compositor == 0 || o.shm == 0 || o.shell == 0 {
		return errors.New("the Wayland compositor does not offer wl_shm and wlr-layer-shell (use --backend x11 for an X11 session)")
	}
	fetch := make(chan familiar.Summary, 1)
	go o.worker()
	go func() {
		t := time.NewTicker(800 * time.Millisecond)
		defer t.Stop()
		for {
			var s familiar.Summary
			c, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
			e := familiar.Control(c, ep, familiar.Command{Action: "status"}, &s)
			cancel()
			if e == nil {
				select {
				case fetch <- s:
				case <-ctx.Done():
					return
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	for _, v := range o.outputs {
		o.openOutput(v)
	}
	tick := time.NewTicker(companionCadence(p, 0))
	defer tick.Stop()
	prefs := time.NewTicker(time.Second)
	defer prefs.Stop()
	before := time.Now()
	for wire.err == nil {
		select {
		case <-ctx.Done():
			return nil
		case msg := <-wire.events:
			wire.dispatch(msg)
		case err := <-wire.errors:
			return fmt.Errorf("Wayland connection: %w", err)
		case msg := <-o.replies:
			o.announce(msg)
		case s := <-fetch:
			o.summary = s
			tick.Reset(companionCadence(o.prefs, artworkFPS(s.Graphics, s.Performance.FPS)))
		case <-prefs.C:
			o.prefs = companionPrefs(dir)
			if o.prefs.Hidden {
				return nil
			}
			if o.prefs.Through {
				o.cancelDrag()
				o.menu = nil
			}
			if o.drag != nil && o.drag.gesture.dragging && time.Since(o.drag.renew) > 3*time.Second {
				o.queue(familiar.Command{Action: "world", Value: "desktop-hold", ID: o.drag.ID})
				o.drag.renew = time.Now()
			}
			tick.Reset(companionCadence(o.prefs, artworkFPS(o.summary.Graphics, o.summary.Performance.FPS)))
			o.reportOutputs()
		case t := <-tick.C:
			if err := o.paint(t, t.Sub(before).Seconds()); err != nil {
				return err
			}
			before = t
		}
	}
	return wire.err
}
func (o *overlay) registry() {
	p := o.wire
	var reg uint32
	reg = p.object(func(v wlEvent) {
		if v.op == 1 {
			key := v.args.u(0)
			if out := o.outputs[key]; out != nil {
				o.closeOutput(out)
				delete(o.outputs, key)
			}
			return
		}
		n := v.args.u(0)
		iface, next := v.args.str(4)
		version := v.args.u(next)
		switch iface {
		case "wl_compositor":
			if o.compositor == 0 {
				o.compositor = p.bind(reg, n, iface, min(4, version), nil)
			}
		case "wl_shm":
			if o.shm == 0 {
				o.shm = p.bind(reg, n, iface, 1, nil)
			}
		case "zwlr_layer_shell_v1":
			if o.shell == 0 {
				o.shell = p.bind(reg, n, iface, 1, nil)
				for _, out := range o.outputs {
					o.openOutput(out)
				}
			}
		case "zxdg_output_manager_v1":
			if o.xdg == 0 {
				o.xdg = p.bind(reg, n, iface, min(3, version), nil)
				for _, out := range o.outputs {
					o.logicalOutput(out)
				}
			}
		case "wl_output":
			if len(o.outputs) >= 16 {
				return
			}
			out := &wlOutput{global: n, info: familiar.DisplayInfo{ID: fmt.Sprintf("output-%d", n), Name: fmt.Sprintf("Output %d", n)}}
			out.id = p.bind(reg, n, iface, min(4, version), func(v wlEvent) {
				switch v.op {
				case 0:
					if !out.logical {
						out.pos = spot{float64(v.args.integer(0)), float64(v.args.integer(4))}
					}
				case 1:
					if v.args.u(0)&1 != 0 {
						out.info.ResolutionX, out.info.ResolutionY = v.args.integer(4), v.args.integer(8)
					}
				case 2:
					o.openOutput(out)
				case 3:
					out.info.DPI = 96 * max(1, v.args.integer(0))
				case 4:
					out.info.ID, _ = v.args.str(0)
				case 5:
					out.info.Name, _ = v.args.str(0)
				}
			})
			o.outputs[n] = out
			o.logicalOutput(out)
		case "wl_seat":
			if o.seat == 0 {
				o.seat = p.bind(reg, n, iface, min(5, version), func(v wlEvent) {
					if v.op == 0 && v.args.u(0)&1 != 0 && o.pointer == 0 {
						o.pointer = p.object(o.pointerEvent)
						p.send(o.seat, 0, words(int(o.pointer)))
					}
				})
			}
		}
	})
	p.send(1, 1, words(int(reg)))
}
func (o *overlay) logicalOutput(out *wlOutput) {
	if o.xdg == 0 || out.xdg != 0 {
		return
	}
	p := o.wire
	out.xdg = p.object(func(v wlEvent) {
		switch v.op {
		case 0:
			out.logical = true
			out.pos = spot{float64(v.args.integer(0)), float64(v.args.integer(4))}
		case 3:
			out.info.ID, _ = v.args.str(0)
		case 4:
			out.info.Name, _ = v.args.str(0)
		}
	})
	p.send(o.xdg, 1, words(int(out.xdg), int(out.id)))
}
func (o *overlay) openOutput(out *wlOutput) {
	if out.surface != 0 || o.compositor == 0 || o.shell == 0 {
		return
	}
	p := o.wire
	out.surface = p.object(nil)
	p.send(o.compositor, 0, words(int(out.surface)))
	out.layer = p.object(func(v wlEvent) {
		switch v.op {
		case 0:
			p.send(out.layer, 6, words(int(v.args.u(0))))
			w, h := v.args.integer(4), v.args.integer(8)
			if w <= 0 || h <= 0 || w > 8192 || h > 8192 || w*h > 9_000_000 {
				p.err = errors.New("Wayland output is outside the supported overlay size")
				return
			}
			if w != out.width || h != out.height {
				out.dropBuffers(p)
				out.width, out.height = w, h
				out.previous = nil
			}
		case 1:
			o.closeOutput(out)
		}
	})
	p.send(o.shell, 0, words(int(out.layer), int(out.surface), int(out.id), 3).string("digital-familiar"))
	p.send(out.layer, 0, words(0, 0))
	p.send(out.layer, 1, words(15))
	p.send(out.layer, 2, words(-1))
	p.send(out.layer, 4, words(0))
	o.inputRegion(out, nil)
	p.send(out.surface, 6, nil)
}
func (o *overlay) closeOutput(out *wlOutput) {
	p := o.wire
	if o.current == out {
		o.current = nil
	}
	if o.drag != nil && o.drag.out == out {
		o.cancelDrag()
	}
	if o.menu != nil && o.menu.out == out {
		o.menu = nil
	}
	if out.xdg != 0 {
		p.send(out.xdg, 0, nil)
		out.xdg = 0
	}
	if out.layer != 0 {
		p.send(out.layer, 7, nil)
	}
	if out.surface != 0 {
		p.send(out.surface, 0, nil)
	}
	out.dropBuffers(p)
	out.surface, out.layer = 0, 0
	out.width, out.height = 0, 0
}
func (out *wlOutput) dropBuffers(p *wlWire) {
	for _, b := range out.buffers {
		p.send(b.id, 0, nil)
		_ = syscall.Munmap(b.data)
	}
	out.buffers = nil
}
func (out *wlOutput) buffer(p *wlWire, shm uint32) (*wlBuffer, error) {
	for _, b := range out.buffers {
		if !b.busy {
			return b, nil
		}
	}
	if len(out.buffers) >= 2 {
		return nil, nil
	}
	size := out.width * out.height * 4
	f, e := os.CreateTemp(os.Getenv("XDG_RUNTIME_DIR"), "familiar-shm-")
	if e != nil {
		return nil, e
	}
	defer f.Close()
	// The compositor retains the descriptor and mapping while the name is removed.
	_ = os.Remove(f.Name())
	if e = f.Truncate(int64(size)); e != nil {
		return nil, e
	}
	data, e := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if e != nil {
		return nil, e
	}
	b := &wlBuffer{data: data}
	b.id = p.object(func(v wlEvent) {
		if v.op == 0 {
			b.busy = false
		}
	})
	pool := p.object(nil)
	p.write(shm, 0, words(int(pool), size), int(f.Fd()))
	p.send(pool, 0, words(int(b.id), 0, out.width, out.height, out.width*4, 0))
	p.send(pool, 1, nil)
	out.buffers = append(out.buffers, b)
	return b, p.err
}
func (o *overlay) inputRegion(out *wlOutput, rects []image.Rectangle) {
	p := o.wire
	r := p.object(nil)
	p.send(o.compositor, 1, words(int(r)))
	for _, box := range rects {
		p.send(r, 1, words(box.Min.X, box.Min.Y, box.Dx(), box.Dy()))
	}
	p.send(out.surface, 5, words(int(r)))
	p.send(r, 0, nil)
}
func (o *overlay) displays() []familiar.DisplayInfo {
	var ds []familiar.DisplayInfo
	for _, v := range o.outputs {
		if v.width == 0 {
			continue
		}
		a := v.info
		a.X, a.Y, a.Width, a.Height = int(v.pos.X), int(v.pos.Y), v.width, v.height
		a.ID, a.Name = clampText(a.ID, 64), clampText(a.Name, 160)
		ds = append(ds, a)
	}
	sort.Slice(ds, func(i, j int) bool {
		if ds[i].X != ds[j].X {
			return ds[i].X < ds[j].X
		}
		if ds[i].Y != ds[j].Y {
			return ds[i].Y < ds[j].Y
		}
		return ds[i].ID < ds[j].ID
	})
	for i, v := range ds {
		if v.ID == o.prefs.Output || o.prefs.Output == "" && v.X == 0 && v.Y == 0 {
			ds[i], ds[0] = ds[0], ds[i]
			break
		}
	}
	if len(ds) > 0 {
		ds[0].Primary = true
	}
	return ds
}

func (o *overlay) reportOutputs() {
	data, _ := json.Marshal(o.displays())
	if s := string(data); s != o.topology {
		o.topology = s
		o.queue(familiar.Command{Action: "desktop-displays", Text: s})
	}
}
func (o *overlay) detail(id, house string) {
	q := url.Values{}
	page := "/"
	if id != "" {
		if f, ok := o.resident(id); ok && f.Guest != nil {
			q.Set("guest", f.Guest.Trip)
			page = "/habitat.html"
		} else {
			q.Set("id", id)
		}
	}
	if house != "" {
		q.Set("house", house)
	}
	cmd := exec.Command("xdg-open", o.ep.URL+page+"?"+q.Encode()+"#key="+url.QueryEscape(o.ep.Token))
	cmd.Stderr = os.Stderr
	if e := cmd.Start(); e != nil {
		o.announce(e.Error())
		return
	}
	go func() { _ = cmd.Wait() }()
}
