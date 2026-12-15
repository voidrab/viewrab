//go:build !windows

package wayland

import (
	"errors"
	"image"
	"math"
	"sync"

	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/platform/desktop"
)

// Opcodes and event numbers of the interfaces a window uses.
const (
	compositorCreateSurface = 0

	surfaceDestroy        = 0
	surfaceAttach         = 1
	surfaceFrame          = 3
	surfaceDamageBuffer   = 9
	surfaceCommit         = 6
	surfaceSetBufferScale = 8 // since wl_surface version 3

	surfacePreferredBufferScale = 2 // event, since wl_surface version 6

	viewporterGetViewport = 1
	viewportDestroy       = 0
	viewportSetDest       = 2

	fractionalGetScale       = 1
	fractionalScaleDestroy   = 0
	fractionalPreferredScale = 0 // event: the scale times 120

	shmCreatePool = 0

	poolCreateBuffer = 0
	poolDestroy      = 1

	bufferDestroy = 0
	bufferRelease = 0

	wmBaseGetXdgSurface = 2
	wmBasePong          = 3
	wmBasePing          = 0

	xdgSurfaceDestroy      = 0
	xdgSurfaceGetToplevel  = 1
	xdgSurfaceAckConfigure = 4
	xdgSurfaceConfigure    = 0

	decorationDestroy     = 0
	decorationGetToplevel = 1
	decorationSetMode     = 1
	decorationConfigure   = 0
	decorationModeClient  = 1
	decorationModeServer  = 2

	activationActivate = 2 // xdg_activation_v1.activate(token, surface)

	toplevelDestroy         = 0
	toplevelSetTitle        = 2
	toplevelSetAppID        = 3
	toplevelShowWindowMenu  = 4
	toplevelMove            = 5
	toplevelResize          = 6
	toplevelSetMinSize      = 8
	toplevelSetMaximized    = 9
	toplevelUnsetMaximized  = 10
	toplevelSetFullscreen   = 11
	toplevelUnsetFullscreen = 12
	toplevelSetMinimized    = 13
	toplevelConfigure       = 0
	toplevelClose           = 1

	toplevelStateMaximized  = 1
	toplevelStateFullscreen = 2
)

// ErrNoGlobal is returned by Open when the compositor lacks a required
// interface.
var ErrNoGlobal = errors.New("wayland: compositor lacks a required interface")

// eventQueue is how many events a window buffers before it starts dropping
// the newest, which keeps a stalled application from blocking dispatch.
const eventQueue = 1024

// Backend is a platform.Platform that opens windows on a Wayland compositor.
type Backend struct {
	c *Client

	compositor, shm, wmBase, seat uint32
	// viewporter and fractional are wp_viewporter and
	// wp_fractional_scale_manager_v1, or zero when the compositor lacks one.
	// With both, a window is drawn at the output's fractional scale. Without,
	// it is drawn at the integer scale wl_surface version 6 prefers, if any.
	viewporter, fractional uint32
	// decoration is zxdg_decoration_manager_v1, or zero when the compositor
	// does not offer it.
	decoration uint32
	// activation is xdg_activation_v1, or zero when the compositor has none.
	activation uint32
	// dataManager is wl_data_device_manager, or zero without one: there is
	// then no clipboard.
	dataManager uint32
	dataVersion uint32 // the version of wl_data_device_manager bound
	clip        clipboard
	dnd         dnd
	// cursorShape is wp_cursor_shape_manager_v1, or zero without one: the
	// client then sets no cursor.
	cursorShape uint32

	in input

	mu      sync.Mutex
	windows map[*window]struct{}
	done    chan struct{}
}

// Open starts a backend on conn, binding wl_compositor, wl_shm and
// xdg_wm_base, and begins dispatching events. Close ends it.
func Open(conn *Conn) (*Backend, error) {
	b := &Backend{c: NewClient(conn), windows: map[*window]struct{}{}, done: make(chan struct{})}
	b.clip.mimes = map[uint32][]string{}
	b.in.repeatRate, b.in.repeatDelay = defaultRepeatRate, defaultRepeatDelay
	if err := b.c.LoadGlobals(); err != nil {
		return nil, err
	}
	var err error
	// Version 6 tells each surface the integer scale it should be drawn at.
	if b.compositor, _, err = b.c.Bind("wl_compositor", 6, nil); err != nil {
		return nil, errors.Join(ErrNoGlobal, err)
	}
	// Fractional scaling is optional and needs both globals: the scale comes
	// from one, and the other shows the larger buffer at the window's size.
	if _, ok := b.c.Global("wp_viewporter"); ok {
		if _, ok := b.c.Global("wp_fractional_scale_manager_v1"); ok {
			b.viewporter, _, _ = b.c.Bind("wp_viewporter", 1, nil)
			b.fractional, _, _ = b.c.Bind("wp_fractional_scale_manager_v1", 1, nil)
		}
	}
	if b.shm, _, err = b.c.Bind("wl_shm", 1, nil); err != nil {
		return nil, errors.Join(ErrNoGlobal, err)
	}
	if b.wmBase, _, err = b.c.Bind("xdg_wm_base", 1, b.onWmBase); err != nil {
		return nil, errors.Join(ErrNoGlobal, err)
	}
	// Cursor shapes are optional. The manager is bound before the seat, whose
	// pointer needs it for its cursor device.
	b.cursorShape, _, _ = b.c.Bind("wp_cursor_shape_manager_v1", 1, nil)
	// The seat is optional: without one, windows receive no input events.
	if b.seat, _, err = b.c.Bind("wl_seat", 5, b.onSeat); err == nil {
		if err := b.c.Roundtrip(); err != nil {
			return nil, err
		}
	}
	// The clipboard, and drag and drop, are optional too, and need a seat.
	if b.seat != 0 {
		if b.dataManager, b.dataVersion, err = b.c.Bind("wl_data_device_manager", 3, nil); err == nil {
			b.clip.device, _ = b.c.Create(b.dataManager, dataManagerGetDevice, b.onDataDevice, func(id uint32, e *Encoder) { e.Uint(id).Uint(b.seat) })
		}
	}
	// zxdg_decoration_manager_v1 is optional. With it, windows ask the
	// compositor to draw their title bar, which it may refuse. Without it,
	// as on GNOME, the application draws its own.
	b.decoration, _, _ = b.c.Bind("zxdg_decoration_manager_v1", 1, nil)
	// xdg_activation_v1 lets a window ask to be brought forward. It is
	// optional: without it, Activate does nothing.
	b.activation, _, _ = b.c.Bind("xdg_activation_v1", 1, nil)
	go b.run()
	return b, nil
}

// New connects to the compositor named by the environment and opens a
// Backend on it.
func New() (*Backend, error) {
	conn, err := Dial()
	if err != nil {
		return nil, err
	}
	b, err := Open(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return b, nil
}

// Close disconnects from the compositor, which ends every window.
func (b *Backend) Close() error {
	err := b.c.Close()
	<-b.done
	return err
}

// run dispatches events until the connection ends, then closes the windows.
func (b *Backend) run() {
	defer close(b.done)
	for b.c.Dispatch() == nil {
	}
	b.in.stopRepeat()
	b.mu.Lock()
	ws := make([]*window, 0, len(b.windows))
	for w := range b.windows {
		ws = append(ws, w)
	}
	b.mu.Unlock()
	for _, w := range ws {
		w.shutdown()
	}
}

// onWmBase answers the compositor's liveness pings.
func (b *Backend) onWmBase(opcode uint16, d *Decoder) {
	if opcode == wmBasePing {
		serial := d.Uint()
		b.c.Send(b.wmBase, wmBasePong, func(e *Encoder) { e.Uint(serial) })
	}
}

// NewWindow opens a window. Its first ResizeEvent and FrameEvent arrive once
// the compositor has configured it.
func (b *Backend) NewWindow(opts platform.WindowOptions) (platform.Window, error) {
	w := &window{b: b, events: make(chan platform.Event, eventQueue), size: opts.Size, scale: 1, bufferScale: 1}
	c := b.c
	// The requests go one after another, as each uses the objects the ones
	// before it made.
	var err error
	for _, step := range []func() error{
		func() (err error) {
			w.surface, err = c.Create(b.compositor, compositorCreateSurface, w.onSurface, func(id uint32, e *Encoder) { e.Uint(id) })
			return err
		},
		w.requestFractionalScale,
		func() (err error) {
			w.xdgSurface, err = c.Create(b.wmBase, wmBaseGetXdgSurface, w.onXdgSurface, func(id uint32, e *Encoder) { e.Uint(id).Uint(w.surface) })
			return err
		},
		func() (err error) {
			w.toplevel, err = c.Create(w.xdgSurface, xdgSurfaceGetToplevel, w.onToplevel, func(id uint32, e *Encoder) { e.Uint(id) })
			return err
		},
		w.requestDecoration,
		func() error { return c.Send(w.toplevel, toplevelSetTitle, func(e *Encoder) { e.String(opts.Title) }) },
		func() error { return c.Send(w.toplevel, toplevelSetAppID, func(e *Encoder) { e.String(opts.AppID) }) },
		func() error {
			return c.Send(w.toplevel, toplevelSetMinSize, func(e *Encoder) { e.Int(int32(opts.MinSize.W)).Int(int32(opts.MinSize.H)) })
		},
		// The initial commit, without a buffer, asks for the first configure.
		func() error { return c.Send(w.surface, surfaceCommit, nil) },
	} {
		err = errors.Join(err, step())
	}
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.windows[w] = struct{}{}
	b.mu.Unlock()
	return w, nil
}

// requestFractionalScale asks the compositor for the window's fractional
// scale and makes the viewport that shows its buffer at the window's size. It
// does nothing without fractional scaling.
func (w *window) requestFractionalScale() error {
	if w.b.fractional == 0 {
		return nil
	}
	c := w.b.c
	var errV, errF error
	w.viewport, errV = c.Create(w.b.viewporter, viewporterGetViewport, nil, func(id uint32, e *Encoder) { e.Uint(id).Uint(w.surface) })
	w.fractional, errF = c.Create(w.b.fractional, fractionalGetScale, w.onFractionalScale, func(id uint32, e *Encoder) { e.Uint(id).Uint(w.surface) })
	return errors.Join(errV, errF)
}

// onFractionalScale takes the scale the compositor prefers for the window.
func (w *window) onFractionalScale(opcode uint16, d *Decoder) {
	if opcode == fractionalPreferredScale {
		w.setScale(float64(d.Uint()) / 120)
	}
}

// onSurface takes the integer scale the compositor prefers for the window,
// unless a fractional one comes instead.
func (w *window) onSurface(opcode uint16, d *Decoder) {
	if opcode == surfacePreferredBufferScale && w.fractional == 0 {
		w.setScale(float64(d.Int()))
	}
}

// setScale draws the window at scale device pixels per window pixel from the
// next frame on. A configured window reports the change in a ResizeEvent and
// asks for a frame.
func (w *window) setScale(scale float64) {
	if !(scale > 0) {
		return
	}
	if w.fractional == 0 {
		scale = math.Round(scale)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if scale == w.scale || w.closed {
		return
	}
	w.scale = scale
	if !w.configured {
		return // the first configure reports it
	}
	w.retireBuffers()
	w.send(platform.ResizeEvent{Size: w.size, Scale: w.scale})
	w.requestFrame()
}

// deviceSize returns the size in device pixels of the window's frames: its
// size at its scale, rounded as paint.NewScaled rounds it. The caller holds
// w.mu.
func (w *window) deviceSize() platform.Size {
	return desktop.Device(w.size, w.scale)
}

// retireBuffers marks the buffers that no longer fit the window's frames
// stale, destroying the idle ones. The caller holds w.mu.
func (w *window) retireBuffers() {
	size := w.deviceSize()
	for _, b := range w.buffers {
		if b.size != size {
			b.stale = true
		}
	}
	w.dropStale()
}

// requestDecoration asks the compositor to draw the window's title bar and
// frame. The compositor answers with the mode it settles on, which the window
// reports in its StateEvents. It does nothing when the compositor does not
// offer zxdg_decoration_manager_v1, and the application then draws them.
func (w *window) requestDecoration() error {
	if w.b.decoration == 0 {
		return nil
	}
	c := w.b.c
	var err error
	w.decoration, err = c.Create(w.b.decoration, decorationGetToplevel, w.onDecoration, func(id uint32, e *Encoder) { e.Uint(id).Uint(w.toplevel) })
	return errors.Join(err, c.Send(w.decoration, decorationSetMode, func(e *Encoder) { e.Uint(decorationModeServer) }))
}

// onDecoration records the decoration mode the compositor chose. It takes
// effect with the next xdg_surface.configure.
func (w *window) onDecoration(opcode uint16, d *Decoder) {
	if opcode == decorationConfigure {
		mode := d.Uint()
		w.mu.Lock()
		w.pending.Decorated = mode == decorationModeServer
		w.mu.Unlock()
	}
}

// window is a Wayland xdg toplevel.
type window struct {
	b                             *Backend
	surface, xdgSurface, toplevel uint32
	decoration                    uint32 // zero without server-side decoration
	// viewport and fractional are the window's wp_viewport and
	// wp_fractional_scale_v1, zero without fractional scaling.
	viewport, fractional uint32
	events               chan platform.Event

	mu sync.Mutex
	// frame is the number of the last frame presented, and damage what
	// changed in each of the last few, by frame number modulo
	// damageHistory.
	frame      uint64
	damage     [damageHistory]image.Rectangle
	last       *buffer             // the buffer of the last frame presented
	size       platform.Size       // in window pixels, which input is given in
	pending    platform.StateEvent // the state of the configure under way
	state      platform.StateEvent // the state last reported
	cursor     platform.Cursor
	configured bool

	// scale is the device pixels per window pixel frames are drawn at.
	// bufferScale is the integer scale last set on the surface, and dest the
	// viewport's destination last set, which a frame updates as it commits.
	scale       float64
	bufferScale int
	dest        platform.Size

	// Frame pacing: the window sends a FrameEvent only when the compositor is
	// ready for a new frame, and at most one at a time. frameCallback is the
	// wl_callback of the last commit until the compositor has shown it, or
	// zero; frameQueued is set from sending a FrameEvent until Present
	// answers it; frameWanted records a frame asked for meanwhile.
	frameCallback            uint32
	frameQueued, frameWanted bool
	closed                   bool
	buffers                  []*buffer
}

// buffer is one wl_buffer backed by shared memory.
type buffer struct {
	id     uint32
	mem    *shmMem
	size   platform.Size
	busy   bool // the compositor still holds it
	stale  bool // no longer the right size; destroy once released
	pool   uint32
	stride int
	// frame is the number of the frame the buffer holds, counting from 1,
	// or 0 for a new one, which holds none.
	frame uint64
}

// damageHistory is how many frames' damage a window remembers: enough to
// bring any buffer it keeps up to date.
const damageHistory = 4

// emit queues ev, dropping it when the application has stalled.
func (w *window) emit(ev platform.Event) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.closed {
		w.send(ev)
	}
}

// send queues ev and reports whether it was queued: it is dropped when the
// application has stalled. The caller holds w.mu and has checked that the
// window is open.
func (w *window) send(ev platform.Event) bool {
	select {
	case w.events <- ev:
		return true
	default:
		return false
	}
}

// requestFrame sends a FrameEvent now if the window may draw, and otherwise
// records that one is wanted: before the first configure, while the compositor
// has yet to show the last frame, and while a FrameEvent is already waiting.
// A frame asked for while one waits is wanted again afterwards, because the
// application may already have drawn that one before the change that asked.
// The caller holds w.mu.
func (w *window) requestFrame() {
	switch {
	case w.closed:
	case !w.configured || w.frameCallback != 0 || w.frameQueued:
		w.frameWanted = true
	default:
		w.frameWanted = false
		w.frameQueued = w.send(platform.FrameEvent{})
	}
}

// onFrame handles the compositor's signal that it has shown the last frame,
// so a new one may be drawn.
func (w *window) onFrame(opcode uint16, _ *Decoder) {
	if opcode != callbackDone {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.frameCallback = 0
	if w.frameWanted {
		w.requestFrame()
	}
}

// onToplevel handles xdg_toplevel.configure and close.
func (w *window) onToplevel(opcode uint16, d *Decoder) {
	switch opcode {
	case toplevelConfigure:
		width, height, states := d.Int(), d.Int(), d.Array()
		w.mu.Lock()
		if width > 0 && height > 0 {
			w.size = platform.Size{W: int(width), H: int(height)}
		}
		w.pending.Maximized, w.pending.Fullscreen = false, false
		for i := 0; i+4 <= len(states); i += 4 {
			switch order.Uint32(states[i:]) {
			case toplevelStateMaximized:
				w.pending.Maximized = true
			case toplevelStateFullscreen:
				w.pending.Maximized, w.pending.Fullscreen = true, true
			}
		}
		w.mu.Unlock()
	case toplevelClose:
		w.emit(platform.CloseEvent{})
	}
}

// onXdgSurface acknowledges a configure and reports the new size.
func (w *window) onXdgSurface(opcode uint16, d *Decoder) {
	if opcode != xdgSurfaceConfigure {
		return
	}
	serial := d.Uint()
	w.b.c.Send(w.xdgSurface, xdgSurfaceAckConfigure, func(e *Encoder) { e.Uint(serial) })
	// The state and the size go out together: a frame asked for in between
	// would reach the application before it knows its first size, and it would
	// not answer.
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.configured = true
	w.retireBuffers()
	if w.pending != w.state {
		w.state = w.pending
		w.send(w.state)
	}
	w.send(platform.ResizeEvent{Size: w.size, Scale: w.scale})
	w.requestFrame()
}

// Events implements platform.Window.
func (w *window) Events() <-chan platform.Event { return w.events }

// Invalidate implements platform.Window. The FrameEvent waits until the
// compositor is ready for a frame, and several requests made meanwhile bring
// one FrameEvent.
func (w *window) Invalidate() {
	w.mu.Lock()
	w.requestFrame()
	w.mu.Unlock()
}

// Activate implements platform.Window with xdg_activation_v1.
func (w *window) Activate(token string) {
	if token == "" || w.b.activation == 0 {
		return
	}
	w.b.c.Send(w.b.activation, activationActivate, func(e *Encoder) { e.String(token).Uint(w.surface) })
}

// SetTitle implements platform.Window.
func (w *window) SetTitle(title string) {
	w.b.c.Send(w.toplevel, toplevelSetTitle, func(e *Encoder) { e.String(title) })
}

// Present implements platform.Window, answering the FrameEvent sent last. A
// frame that does not match the window's current size at its scale is
// dropped, as is one there is no memory for; a frame wanted meanwhile is then
// sent at once.
func (w *window) Present(img *image.RGBA) {
	size := platform.Size{W: img.Rect.Dx(), H: img.Rect.Dy()}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.frameQueued = false
	if w.closed || !w.configured {
		return
	}
	var buf *buffer
	if size == w.deviceSize() {
		buf = w.freeBuffer(size)
	}
	if buf == nil {
		if w.frameWanted {
			w.requestFrame()
		}
		return
	}
	// Only what changed since the frame shown last is reported to the
	// compositor, which then copies that alone: found by comparing with that
	// frame's buffer. buf may hold an older frame, so what changed in the
	// frames since is written into it too.
	whole := image.Rectangle{Max: image.Pt(size.W, size.H)}
	var damage image.Rectangle
	switch last := w.last; {
	case last == buf && buf.frame == w.frame:
		damage = desktop.UpdateBGRA(buf.mem.data, buf.stride, img, whole)
	case last != nil && last.frame == w.frame && last.size == size && buf.frame != 0 && w.frame-buf.frame < damageHistory:
		damage = desktop.DiffBGRA(last.mem.data, last.stride, img)
		area := damage
		for f := buf.frame + 1; f <= w.frame; f++ {
			area = area.Union(w.damage[f%damageHistory])
		}
		desktop.UpdateBGRA(buf.mem.data, buf.stride, img, area)
	default:
		damage = whole
		desktop.CopyBGRA(buf.mem.data, buf.stride, img)
	}
	w.frame++
	w.damage[w.frame%damageHistory] = damage
	buf.frame, w.last = w.frame, buf
	buf.busy = true
	c := w.b.c
	// The buffer is shown at the window's size: by the viewport with
	// fractional scaling, else by the surface's integer scale.
	if w.viewport != 0 && w.dest != w.size {
		w.dest = w.size
		c.Send(w.viewport, viewportSetDest, func(e *Encoder) { e.Int(int32(w.size.W)).Int(int32(w.size.H)) })
	}
	if bs := int(w.scale); w.viewport == 0 && bs != w.bufferScale {
		w.bufferScale = bs
		c.Send(w.surface, surfaceSetBufferScale, func(e *Encoder) { e.Int(int32(bs)) })
	}
	c.Send(w.surface, surfaceAttach, func(e *Encoder) { e.Uint(buf.id).Int(0).Int(0) })
	if !damage.Empty() {
		c.Send(w.surface, surfaceDamageBuffer, func(e *Encoder) {
			e.Int(int32(damage.Min.X)).Int(int32(damage.Min.Y)).Int(int32(damage.Dx())).Int(int32(damage.Dy()))
		})
	}
	// The compositor signals on this callback when it is ready for the next
	// frame, which paces drawing to what it shows.
	w.frameCallback, _ = c.Create(w.surface, surfaceFrame, w.onFrame, func(id uint32, e *Encoder) { e.Uint(id) })
	c.Send(w.surface, surfaceCommit, nil)
}

// freeBuffer returns an idle buffer of size, creating one when no idle buffer
// of that size exists. It returns nil if the memory cannot be allocated. The
// caller holds w.mu.
func (w *window) freeBuffer(size platform.Size) *buffer {
	for _, b := range w.buffers {
		if !b.busy && !b.stale && b.size == size {
			return b
		}
	}
	var buf *buffer
	buf = w.b.newBuffer(size, func() { w.release(buf) })
	if buf == nil {
		return nil
	}
	w.buffers = append(w.buffers, buf)
	return buf
}

// newBuffer creates a buffer of size in its own shared memory, calling
// release whenever the compositor releases it. It returns nil if the memory
// cannot be allocated.
func (b *Backend) newBuffer(size platform.Size, release func()) *buffer {
	stride := size.W * 4
	mem, err := newShmMem(stride * size.H)
	if err != nil {
		return nil
	}
	c := b.c
	buf := &buffer{mem: mem, size: size, stride: stride}
	buf.pool, _ = c.Create(b.shm, shmCreatePool, nil, func(id uint32, e *Encoder) { e.Uint(id).FD(mem.fd).Int(int32(len(mem.data))) })
	buf.id, _ = c.Create(buf.pool, poolCreateBuffer, func(opcode uint16, _ *Decoder) {
		if opcode == bufferRelease {
			release()
		}
	}, func(id uint32, e *Encoder) {
		e.Uint(id).Int(0).Int(int32(size.W)).Int(int32(size.H)).Int(int32(stride)).Uint(shmFormatARGB8888)
	})
	// The buffer keeps the pool's memory alive; the pool object is not needed.
	c.Send(buf.pool, poolDestroy, nil)
	return buf
}

// release marks buf idle, destroying it when it is no longer wanted.
func (w *window) release(buf *buffer) {
	w.mu.Lock()
	defer w.mu.Unlock()
	buf.busy = false
	w.dropStale()
}

// dropStale destroys the idle buffers that no longer fit. The caller holds
// w.mu.
func (w *window) dropStale() {
	kept := w.buffers[:0]
	for _, b := range w.buffers {
		if b.stale && !b.busy {
			w.b.c.Send(b.id, bufferDestroy, nil)
			b.mem.free()
			if w.last == b {
				w.last = nil // its memory is gone, so it cannot be compared with
			}
			continue
		}
		kept = append(kept, b)
	}
	w.buffers = kept
}

// Close implements platform.Window: it destroys the window's objects and
// closes the Events channel.
func (w *window) Close() {
	c := w.b.c
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	for _, b := range w.buffers {
		b.stale = true
		b.busy = false
	}
	w.dropStale()
	w.mu.Unlock()
	if w.decoration != 0 {
		c.Send(w.decoration, decorationDestroy, nil)
	}
	if w.fractional != 0 {
		c.Send(w.fractional, fractionalScaleDestroy, nil)
		c.Send(w.viewport, viewportDestroy, nil)
	}
	c.Send(w.toplevel, toplevelDestroy, nil)
	c.Send(w.xdgSurface, xdgSurfaceDestroy, nil)
	c.Send(w.surface, surfaceDestroy, nil)
	w.shutdown()
}

// shutdown ends the window's event stream.
func (w *window) shutdown() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	close(w.events)
	w.b.mu.Lock()
	delete(w.b.windows, w)
	w.b.mu.Unlock()
}
