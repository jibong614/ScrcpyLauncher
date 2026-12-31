package main

import (
	"sync/atomic"
	"time"
	"unsafe"
)

// looking holds the mirroring window while mouse look is on. barLoop hides the cursor above it.
var looking atomic.Uintptr

// gamer is the input loop's side of a wire: it reads keys and mouse and sends fingers.
type gamer struct {
	p           player
	remainder   int
	right, mid  bool
	home        point // cursor position before mouse look
	size        point32
	lookChecked int
	rec         recorder
}

func rawKey(v int) bool { return call(u, "GetAsyncKeyState", uintptr(v))&0x8001 != 0 }

// pack turns the events into messages for the phone.
func (g *gamer) pack(ev []touchEvent) (b []byte) {
	for _, e := range ev {
		b = appendTouch(b, e, g.size.X, g.size.Y)
	}
	return
}
func (g *gamer) stop(w *wire) {
	ev := g.p.rest()
	g.rec.s.add(ev, time.Now(), g.size.X, g.size.Y)
	b := g.pack(ev)
	if w != nil {
		w.send(b)
	}
	g.lookEnd()
}
func (g *gamer) lookEnd() {
	if g.lookChecked != 0 {
		g.lookChecked = 0
		looking.Store(0)
		call(u, "ClipCursor", 0)
		move(g.home)
	}
}

// skip marks the keys that are held now as seen, so that they do not press in a new layout.
func (g *gamer) skip(m Mapping) {
	for i, n := range m.Keys {
		g.p.prev[i] = codes[n] > 0 && key(codes[n])
	}
}
func (g *gamer) tick(c Config, h uintptr, w *wire, reader *wheelReader, allow, paused bool) {
	var client rect
	var base, cur point
	if key(18) || key(91) || key(92) || call(u, "GetClientRect", h, uintptr(unsafe.Pointer(&client))) == 0 || call(u, "ClientToScreen", h, uintptr(unsafe.Pointer(&base))) == 0 || call(u, "GetCursorPos", uintptr(unsafe.Pointer(&cur))) == 0 || client.R < 16 || client.B < 16 {
		g.stop(w)
		reader.take()
		return
	}
	var mi monitor
	mi.Size = uint32(unsafe.Sizeof(mi))
	call(u, "GetMonitorInfoW", call(u, "MonitorFromWindow", h, 2), uintptr(unsafe.Pointer(&mi)))
	filled := call(u, "IsZoomed", h) != 0 || client.R == mi.Bounds.R-mi.Bounds.L && client.B == mi.Bounds.B-mi.Bounds.T
	f := frame{Now: time.Now(), Click: rawKey(1), Both: key(17), Zoom: c.Step}
	f.W, f.H = w.screen(client.R, client.B, filled)
	g.size = point32{f.W, f.H}
	box := contain(client.R, client.B, f.W, f.H)
	bw, bh := float64(box.R-box.L), float64(box.B-box.T)
	f.Cursor = point32{int32(float64(cur.X-base.X-box.L) * float64(f.W) / bw), int32(float64(cur.Y-base.Y-box.T) * float64(f.H) / bh)}
	f.Inside = inside(h, cur) && f.clamp(f.Cursor) == f.Cursor
	var out []byte
	m := c.Map
	if !allow || paused {
		if g.p.look != 0 {
			g.stop(w)
		}
		m.On = false
	}
	bound := [3]bool{}
	if m.On && !key(16) && (!key(17) || f.Click) {
		for i, n := range m.Keys {
			switch code := codes[n]; {
			case code == 0:
			case code == 1:
				f.Keys[i] = f.Click && g.p.look != 0
			case code == 2 || code == 4:
				bound[code/2] = true
				f.Keys[i] = key(code) && (g.p.prev[i] || g.p.look != 0 || f.Inside)
			default:
				f.Keys[i] = key(code)
			}
		}
	}
	wheel, dx, dy := reader.take()
	if g.p.look != 0 {
		f.DX, f.DY = dx, dy
	}
	if wheel != 0 && (f.Inside || g.p.look != 0) && !key(16) {
		steps, rest := steps(0, g.remainder, wheel)
		g.remainder = rest
		if c.Wheel && !paused {
			if c.Reverse {
				steps = -steps
			}
			g.p.queue = max(-4, min(4, g.p.queue+steps))
		} else if steps != 0 {
			out = appendScroll(out, f.Cursor, f.W, f.H, steps)
		}
	}
	// Mouse buttons without a mapped touch keep their usual meaning: back and home.
	right, mid := key(2), key(4)
	if f.Inside && g.p.look == 0 {
		if right && !g.right && !bound[1] {
			out = append(out, 4, 0, 4, 1)
		}
		if mid && !g.mid && !bound[2] {
			out = appendKey(out, 3)
		}
	}
	g.right, g.mid = right, mid
	ev := g.p.play(m, f)
	g.rec.s.add(ev, f.Now, f.W, f.H)
	out = append(out, g.pack(ev)...)
	w.send(out)
	if m.On {
		if g.p.wrong {
			setWarn(warnRotate)
		} else {
			clearWarn(warnRotate)
		}
	}
	if g.p.look != g.lookChecked {
		if g.p.look == 0 {
			g.lookEnd()
			note("시점 이동 꺼짐")
		} else {
			if g.lookChecked == 0 {
				g.home = cur
			}
			g.lookChecked = g.p.look
			looking.Store(h)
			note("시점 이동 켜짐 • " + names[m.Keys[g.p.look]] + " 키를 다시 누르면 꺼집니다.")
		}
	}
	if g.lookChecked != 0 {
		// Windows drops the clip now and then, so it is renewed. Raw input still reports movement.
		x, y := base.X+client.R/2, base.Y+client.B/2
		r := rect{x, y, x + 1, y + 1}
		call(u, "ClipCursor", uintptr(unsafe.Pointer(&r)))
	}
}
