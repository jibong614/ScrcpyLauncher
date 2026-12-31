package main

import (
	"syscall"
	"time"
	"unsafe"
)

type mouseDevice struct {
	Page, Usage uint16
	Flags       uint32
	Target      uintptr
}
type wheelReader struct {
	window     uintptr
	registered bool
	buf        [2048]uint64
	remainder  int
	retry      time.Time
}

func openWheel() *wheelReader {
	// A message-only static window on the input thread; no global mouse hook.
	h := call(u, "CreateWindowExW", 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("STATIC"))), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	return &wheelReader{window: h}
}
func (r *wheelReader) close() {
	r.enable(false)
	if r.window != 0 {
		call(u, "DestroyWindow", r.window)
	}
}
func (r *wheelReader) enable(on bool) bool {
	if on == r.registered {
		return on
	}
	if on && time.Now().Before(r.retry) {
		return false
	}
	dev := mouseDevice{Page: 1, Usage: 2, Flags: 1}
	if on {
		dev.Flags = 0x100
		dev.Target = r.window
	}
	if r.window == 0 || call(u, "RegisterRawInputDevices", uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev)) == 0 {
		r.retry = time.Now().Add(2 * time.Second)
		if on {
			setWarn(warnWheel)
		}
		return false
	}
	r.registered = on
	r.remainder = 0
	if on {
		clearWarn(warnWheel)
	} else {
		r.read()
	}
	return on
}
func (r *wheelReader) read() int {
	sum, _, _ := r.take()
	return sum
}
func (r *wheelReader) take() (int, int, int) {
	if r.window == 0 {
		return 0, 0, 0
	}
	sz := uint32(unsafe.Sizeof(r.buf))
	count := uint32(call(u, "GetRawInputBuffer", uintptr(unsafe.Pointer(&r.buf[0])), uintptr(unsafe.Pointer(&sz)), 24))
	if count == 0 || count == ^uint32(0) {
		return 0, 0, 0
	}
	return rawMouse(unsafe.Slice((*byte)(unsafe.Pointer(&r.buf[0])), int(unsafe.Sizeof(r.buf))), count)
}
func (r *wheelReader) poll(h uintptr) {
	delta := r.read()
	if delta == 0 {
		return
	}
	if active != 0 && active != -2 || key(18) || key(16) || (!ctrl && key(17)) || h != call(u, "GetForegroundWindow") {
		r.remainder = 0
		return
	}
	var p point
	var box rect
	if call(u, "GetCursorPos", uintptr(unsafe.Pointer(&p))) == 0 || !inside(h, p) || call(u, "ScreenToClient", h, uintptr(unsafe.Pointer(&p))) == 0 || call(u, "GetClientRect", h, uintptr(unsafe.Pointer(&box))) == 0 || p.X < 0 || p.Y < 0 || p.X >= box.R || p.Y >= box.B {
		r.remainder = 0
		return
	}
	queue, r.remainder = steps(queue, r.remainder, delta)
}
