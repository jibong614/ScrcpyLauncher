package main

import (
	"runtime"
	"time"
	"unsafe"
)

type point struct{ X, Y int32 }

var released = make(chan struct{})
var hwnd uintptr
var active, queue, step, dirn int
var ctrl, lastF9, lastF8 bool
var lastLayout int
var before [slots]bool
var origin point

// Aspect of the spot that raised warnRotate; 0 when there is nothing to clear.
var warnAspect float64

const warnRotate = "화면 방향이 다릅니다. 키매핑 화면을 다시 불러오세요."
const warnWheel = "휠 인식 실패 • Ctrl + 왼쪽 드래그를 사용하세요."

func setWarn(text string) {
	mu.Lock()
	state.Warn = text
	mu.Unlock()
}

// Clear only the given warning so that an unrelated one stays visible.
func clearWarn(text string) {
	mu.Lock()
	if state.Warn == text {
		state.Warn = ""
	}
	mu.Unlock()
}

func key(v int) bool { return v > 0 && call(u, "GetAsyncKeyState", uintptr(v))&0x8000 != 0 }
func move(p point)   { call(u, "SetCursorPos", uintptr(p.X), uintptr(p.Y)) }
func inside(h uintptr, p point) bool {
	return h != 0 && call(u, "WindowFromPoint", uintptr(uint32(p.X))|uintptr(uint32(p.Y))<<32) == h
}
func end() {
	if active != 0 {
		call(u, "mouse_event", 4, 0, 0, 0, 0)
	}
	if ctrl {
		call(u, "keybd_event", 0xA2, 0x1d, 2, 0)
		ctrl = false
	}
	if active != 0 && hwnd == call(u, "GetForegroundWindow") {
		move(origin)
	}
	active = 0
	step = 0
}

func inputLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(released)
	var msg [64]byte
	reader := openWheel()
	defer reader.close()
	defer end()
	var g gamer
	var hand *wire
	defer func() { g.stop(hand) }()
	for {
		select {
		case <-finished:
			return
		default:
		}
		// Service sent messages without consuming WM_INPUT before the batch read.
		call(u, "PeekMessageW", uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 0x00400000)
		mu.Lock()
		pid := 0
		c := cfg
		paused := state.Paused
		if run != nil && !current.View {
			pid = run.Process.Pid
		}
		allowKeys := state.KActive
		c.Map.On = allowKeys
		c.Wheel = state.WActive
		if !state.KActive && state.Warn == warnRotate || !state.WActive && state.Warn == warnWheel {
			state.Warn = ""
		}
		if hand != fingers {
			g.stop(nil)
			mu.Unlock()
			g.rec.reset()
			mu.Lock()
			hand = fingers
		}
		allowMouse := current.Map.On || current.Wheel || current.Mouse == "sdk"
		mu.Unlock()
		h := call(u, "GetForegroundWindow")
		var p uint32
		if pid != 0 {
			call(u, "GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&p)))
		}
		if pid == 0 || int(p) != pid {
			h = 0
		}
		if hwnd != h {
			end()
			g.stop(hand)
			if g.rec.s.on {
				g.rec.finish("미러링 창을 벗어났습니다. ")
			}
			g.rec.down = nil
			rawKey(1) // forget a click made in another window
			hwnd = h
			queue = 0
			before = [slots]bool{}
		}
		if h != 0 {
			f := key(120)
			if f && !lastF9 {
				paused = !paused
				mu.Lock()
				state.Paused = paused
				mu.Unlock()
			}
			lastF9 = f
			f = key(119)
			if f && !lastF8 && allowKeys {
				switchLayout()
			}
			lastF8 = f
			if g.rec.pressed() {
				if hand == nil {
					note("조작 녹화는 고급 설정에서 '여러 키 동시에 누르기'를 켜고 다시 연결해야 합니다.")
				} else {
					g.rec.toggle(&g, allowKeys && !paused)
				}
			}
		}
		// Release the finger of the old layout, and do not press keys that are still held in the new one.
		if c.Layout != lastLayout {
			end()
			g.stop(hand)
			g.skip(c.Map)
			lastLayout = c.Layout
			for i, n := range c.Map.Keys {
				before[i] = key(codes[n])
			}
		}
		if hand != nil {
			if h == 0 {
				reader.enable(false)
				time.Sleep(30 * time.Millisecond)
				continue
			}
			reader.enable(true)
			g.rec.watch(c)
			g.tick(c, h, hand, reader, allowKeys && !g.rec.quiet(), paused)
			time.Sleep(6 * time.Millisecond)
			continue
		}
		// A manual drag or resize must never compete with generated input.
		dragging := h != 0 && active == 0 && key(1)
		wheel := h != 0 && c.Wheel && allowMouse && !paused && !dragging
		if reader.enable(wheel) {
			reader.poll(h)
		} else {
			queue = 0
			if active == -2 {
				end()
			}
		}
		if h == 0 || paused || dragging || key(18) || key(91) || key(92) || key(16) || (!ctrl && key(17)) {
			end()
			queue = 0
		} else {
			if allowKeys || active != 0 || queue != 0 {
				tick(c, h, allowKeys)
			}
		}
		if h == 0 {
			time.Sleep(55 * time.Millisecond)
		} else {
			time.Sleep(8 * time.Millisecond)
		}
	}
}
func tick(c Config, h uintptr, allow bool) {
	var box [4]int32
	var base, cur point
	if call(u, "GetClientRect", h, uintptr(unsafe.Pointer(&box))) == 0 || call(u, "ClientToScreen", h, uintptr(unsafe.Pointer(&base))) == 0 || call(u, "GetCursorPos", uintptr(unsafe.Pointer(&cur))) == 0 {
		end()
		return
	}
	w, b := box[2], box[3]
	if w < 16 || b < 16 {
		end()
		return
	}
	if active == 0 && key(1) {
		queue = 0
		return
	}
	if active == -2 || queue != 0 && active == 0 {
		if active == 0 {
			dirn = 1
			if queue < 0 {
				dirn = -1
			}
			queue -= dirn
			if c.Reverse {
				dirn = -dirn
			}
			origin = cur
			step = 0
		}
		if step > 6 {
			end()
			return
		}
		pt := point{base.X + w/2 + int32(pinch(c.Step, dirn, step)*float64(min(w, b))), base.Y + b/2}
		if !inside(h, pt) || h != call(u, "GetForegroundWindow") {
			end()
			queue = 0
			return
		}
		if step == 0 {
			active = -2
			ctrl = true
			call(u, "keybd_event", 0xA2, 0x1d, 0, 0)
		}
		move(pt)
		if step == 0 {
			call(u, "mouse_event", 2, 0, 0, 0, 0)
		}
		step++
		return
	}
	m := c.Map
	if !allow || !m.On {
		end()
		return
	}
	if warnAspect > 0 && (w > b) == (warnAspect > 1) {
		clearWarn(warnRotate)
		warnAspect = 0
	}
	var d [slots]bool
	for i, n := range m.Keys {
		// Mouse buttons and mouse look need the separate input connection.
		d[i] = codes[n] > 4 && m.Kinds[i] != kindLook && key(codes[n])
	}
	prev := before
	before = d
	if active > 0 {
		if !d[active] {
			end()
		}
		return
	}
	idx := 0
	dx, dy, stick := vector(d, float64(min(w, b))*float64(radii[m.Radius])/100)
	if !stick || m.Points[0].Aspect == 0 {
		end()
		for i := 5; i < slots; i++ {
			if d[i] && !prev[i] && m.Points[i].Aspect > 0 {
				idx = i
				break
			}
		}
		if idx == 0 {
			return
		}
	}
	a := m.Points[idx].Aspect
	if a <= 0 {
		return
	}
	left, top, w, b, ok := letterbox(w, b, a)
	if !ok {
		end()
		setWarn(warnRotate)
		warnAspect = a
		return
	}
	base.X += left
	base.Y += top
	x, y, ok := m.Points[idx].coord(w, b)
	if !ok {
		end()
		return
	}
	if active == -1 {
		x = max(0, min(w-1, x+dx))
		y = max(0, min(b-1, y+dy))
	}
	pt := point{base.X + x, base.Y + y}
	if !inside(h, pt) || h != call(u, "GetForegroundWindow") {
		end()
		return
	}
	if active == 0 {
		if warnAspect > 0 {
			clearWarn(warnRotate)
			warnAspect = 0
		}
		origin = cur
		move(pt)
		call(u, "mouse_event", 2, 0, 0, 0, 0)
		active = idx
		if idx == 0 {
			active = -1
		}
	} else if pt != cur {
		move(pt)
	}
}
