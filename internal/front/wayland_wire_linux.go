//go:build linux && !android

package front

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// The Linux frontend speaks only wl_output, wl_seat, wl_compositor, wl_shm
// and layer-shell. Keeping these messages here permits the same static Go
// binary to run without display libraries on a headless host.
type wlEvent struct {
	id   uint32
	op   uint16
	args wlArgs
}
type wlArgs []byte

func (a wlArgs) u(i int) uint32 {
	if i < 0 || i+4 > len(a) {
		return 0
	}
	return binary.NativeEndian.Uint32(a[i : i+4])
}
func (a wlArgs) integer(i int) int { return int(int32(a.u(i))) }
func (a wlArgs) str(i int) (string, int) {
	n := int(a.u(i))
	if n < 1 || n > len(a)-i-4 {
		return "", len(a)
	}
	return string(a[i+4 : i+3+n]), i + 4 + (n+3)&^3
}
func words(values ...int) wlArgs {
	a := make(wlArgs, 0, len(values)*4)
	for _, v := range values {
		a = binary.NativeEndian.AppendUint32(a, uint32(v))
	}
	return a
}
func (a wlArgs) string(s string) wlArgs {
	n := len(s) + 1
	a = binary.NativeEndian.AppendUint32(a, uint32(n))
	a = append(a, s...)
	return append(a, make([]byte, ((n+3)&^3)-(n-1))...)
}

type wlWire struct {
	conn     *net.UnixConn
	events   chan wlEvent
	errors   chan error
	done     chan struct{}
	handlers map[uint32]func(wlEvent)
	next     uint32
	free     []uint32
	err      error
}

func openWayland() (*wlWire, error) {
	name := os.Getenv("WAYLAND_DISPLAY")
	if name == "" {
		name = "wayland-0"
	}
	if !filepath.IsAbs(name) {
		runtime := os.Getenv("XDG_RUNTIME_DIR")
		if runtime == "" {
			return nil, errors.New("XDG_RUNTIME_DIR is required for Wayland")
		}
		name = filepath.Join(runtime, name)
	}
	conn, e := net.DialUnix("unix", nil, &net.UnixAddr{Name: name, Net: "unix"})
	if e != nil {
		return nil, e
	}
	p := &wlWire{conn: conn, events: make(chan wlEvent, 64), errors: make(chan error, 1), done: make(chan struct{}), handlers: map[uint32]func(wlEvent){}, next: 2}
	p.handlers[1] = func(v wlEvent) {
		switch v.op {
		case 0:
			s, _ := v.args.str(8)
			p.err = fmt.Errorf("Wayland object %d error %d: %s", v.args.u(0), v.args.u(4), s)
		case 1:
			id := v.args.u(0)
			delete(p.handlers, id)
			p.free = append(p.free, id)
		}
	}
	go p.read()
	return p, nil
}
func (p *wlWire) read() {
	var header [8]byte
	for {
		if _, e := io.ReadFull(p.conn, header[:]); e != nil {
			p.errors <- e
			return
		}
		flags := binary.NativeEndian.Uint32(header[4:])
		size := int(flags >> 16)
		if size < 8 || size%4 != 0 {
			p.errors <- errors.New("invalid Wayland event")
			return
		}
		a := make(wlArgs, size-8)
		if _, e := io.ReadFull(p.conn, a); e != nil {
			p.errors <- e
			return
		}
		select {
		case p.events <- wlEvent{binary.NativeEndian.Uint32(header[:4]), uint16(flags), a}:
		case <-p.done:
			return
		}
	}
}
func (p *wlWire) close() { close(p.done); _ = p.conn.Close() }
func (p *wlWire) object(handler func(wlEvent)) uint32 {
	var id uint32
	if n := len(p.free); n > 0 {
		id = p.free[n-1]
		p.free = p.free[:n-1]
	} else {
		id = p.next
		p.next++
	}
	p.handlers[id] = handler
	return id
}
func (p *wlWire) dispatch(v wlEvent) {
	if f := p.handlers[v.id]; f != nil {
		f(v)
	}
}
func (p *wlWire) send(id uint32, op uint16, a wlArgs) { p.write(id, op, a, -1) }
func (p *wlWire) write(id uint32, op uint16, a wlArgs, fd int) {
	if p.err != nil {
		return
	}
	m := words(int(id), ((len(a)+8)<<16)|int(op))
	m = append(m, a...)
	_ = p.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if fd >= 0 {
		n, _, e := p.conn.WriteMsgUnix(m, syscall.UnixRights(fd), nil)
		if e == nil && n < len(m) {
			_, e = p.conn.Write(m[n:])
		}
		p.err = e
	} else {
		_, p.err = p.conn.Write(m)
	}
}
func (p *wlWire) roundtrip() error {
	done := false
	id := p.object(func(wlEvent) { done = true })
	p.send(1, 0, words(int(id)))
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	for !done && p.err == nil {
		select {
		case v := <-p.events:
			p.dispatch(v)
		case e := <-p.errors:
			return e
		case <-timeout.C:
			return errors.New("Wayland compositor did not respond")
		}
	}
	return p.err
}
func (p *wlWire) bind(registry, name uint32, iface string, version uint32, handler func(wlEvent)) uint32 {
	id := p.object(handler)
	msg := words(int(name)).string(iface)
	msg = append(msg, words(int(version), int(id))...)
	p.send(registry, 0, msg)
	return id
}
