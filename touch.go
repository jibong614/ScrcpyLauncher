package main

import (
	"encoding/binary"
	"math"
	"time"
)

// What a touch slot does while its key is held.
const (
	kindTap    = iota // press and hold
	kindRepeat        // press again and again
	kindAim           // drag from the spot toward the mouse, release to cast
	kindLook          // a key that turns mouse look on and off
	kindMacro         // tap several places one after another
	kinds
)

// The number a kind uses: presses per second, reach in % of the short side, mouse speed in %.
var argLimits = [kinds][3]int{{0, 0, 0}, {2, 20, 8}, {4, 40, 14}, {20, 400, 100}, {0, 0, 0}} // min, max, default

// arg returns the value of slot i; 0 stands for the default, as in layouts of older versions.
func (m Mapping) arg(i int) int {
	l := argLimits[m.Kinds[i]]
	if m.Args[i] == 0 {
		return l[2]
	}
	return max(l[0], min(l[1], m.Args[i]))
}

const (
	touchDown = 0
	touchUp   = 1
	touchMove = 2
)

type touchEvent struct {
	Action byte
	ID     int
	At     point32
}

// Finger numbers besides the slots. The phone side accepts ten fingers at a time.
const (
	fingerMouse = 100 + iota
	fingerMirror
	fingerPinchA
	fingerPinchB
	maxFingers = 10
)

// tapeFinger numbers the fingers of the recorded macro in slot i.
func tapeFinger(i, f int) int { return 1000 + i*maxFingers + f }

// appendTouch encodes INJECT_TOUCH_EVENT of the scrcpy control protocol.
func appendTouch(b []byte, e touchEvent, w, h int32) []byte {
	b = append(b, 2, e.Action)
	b = binary.BigEndian.AppendUint64(b, uint64(e.ID))
	b = appendPosition(b, e.At, w, h)
	pressure := uint16(0xffff)
	if e.Action == touchUp {
		pressure = 0
	}
	b = binary.BigEndian.AppendUint16(b, pressure)
	return append(b, 0, 0, 0, 0, 0, 0, 0, 0) // no mouse buttons
}
func appendPosition(b []byte, p point32, w, h int32) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(p.X))
	b = binary.BigEndian.AppendUint32(b, uint32(p.Y))
	b = binary.BigEndian.AppendUint16(b, uint16(w))
	return binary.BigEndian.AppendUint16(b, uint16(h))
}

// appendScroll encodes INJECT_SCROLL_EVENT for whole wheel steps.
func appendScroll(b []byte, p point32, w, h int32, steps int) []byte {
	b = appendPosition(append(b, 3), p, w, h)
	v := max(-32768, min(32767, steps*32768/16))
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint16(b, uint16(int16(v)))
	return append(b, 0, 0, 0, 0)
}

// appendKey encodes a complete press of an Android key.
func appendKey(b []byte, code uint32) []byte {
	for action := byte(0); action < 2; action++ {
		b = binary.BigEndian.AppendUint32(append(b, 0, action), code)
		b = append(b, 0, 0, 0, 0, 0, 0, 0, 0)
	}
	return b
}

// frame is the input at one moment, already in pixels of the phone screen.
type frame struct {
	Now    time.Time
	W, H   int32
	Keys   [slots]bool
	Cursor point32
	Click  bool // left button is down
	Inside bool // the cursor is over the image
	Both   bool // Ctrl: a second finger mirrors the first
	DX, DY int  // raw mouse movement
	Zoom   int  // finger travel of one wheel step
}

// player turns keys and mouse into fingers. Every finger has its own number, so all can be down together.
type player struct {
	held       map[int]point32
	out        []touchEvent
	prev, drop [slots]bool
	due        [slots]time.Time
	click      bool
	look       int // slot of the active mouse look, 0 when off
	lookX      float64
	lookY      float64
	lookSeen   time.Time
	queue      int // waiting wheel steps
	zoomDir    int
	zoomAt     int
	w, h       int32
	runs       [slots]macroRun
	wrong      bool // the last used spot belongs to the other screen orientation
}

func (p *player) press(id int, at point32) bool {
	if _, on := p.held[id]; on || len(p.held) >= maxFingers {
		return on
	}
	if p.held == nil {
		p.held = map[int]point32{}
	}
	p.held[id] = at
	p.out = append(p.out, touchEvent{touchDown, id, at})
	return true
}
func (p *player) move(id int, at point32) {
	if old, on := p.held[id]; on && old != at {
		p.held[id] = at
		p.out = append(p.out, touchEvent{touchMove, id, at})
	}
}
func (p *player) lift(id int) {
	if at, on := p.held[id]; on {
		delete(p.held, id)
		p.out = append(p.out, touchEvent{touchUp, id, at})
	}
}

// rest lifts every finger and turns mouse look off.
func (p *player) rest() []touchEvent {
	p.out = nil
	for id := range p.held {
		p.lift(id)
	}
	p.look, p.queue, p.zoomDir = 0, 0, 0
	p.drop = [slots]bool{}
	p.runs = [slots]macroRun{}
	return p.out
}

// approach moves from a toward b by at most step, so a game sees a drag and not a jump.
func approach(a, b point32, step float64) point32 {
	x, y := float64(b.X-a.X), float64(b.Y-a.Y)
	n := math.Hypot(x, y)
	if n <= step {
		return b
	}
	return point32{a.X + int32(math.Round(x*step/n)), a.Y + int32(math.Round(y*step/n))}
}
func (f frame) clamp(p point32) point32 {
	return point32{max(0, min(f.W-1, p.X)), max(0, min(f.H-1, p.Y))}
}
func (f frame) spot(s Spot) (point32, bool) {
	if s.Aspect <= 0 || (f.W > f.H) != (s.Aspect > 1) {
		return point32{}, false
	}
	return f.clamp(point32{int32(math.Round(s.X * float64(f.W-1))), int32(math.Round(s.Y * float64(f.H-1)))}), true
}

// aim returns where the finger of a skill has to be: toward the cursor as seen from the screen centre.
func (f frame) aim(from point32, reach float64) point32 {
	x, y := float64(f.Cursor.X-f.W/2), float64(f.Cursor.Y-f.H/2)
	full := float64(min(f.W, f.H)) * .3
	n := max(full, math.Hypot(x, y))
	return f.clamp(point32{from.X + int32(math.Round(x*reach/n)), from.Y + int32(math.Round(y*reach/n))})
}

// play returns the finger events of this frame.
func (p *player) play(m Mapping, f frame) []touchEvent {
	p.out = nil
	if p.w != f.W || p.h != f.H {
		// Numbers from before a rotation have no meaning any more.
		if p.w != 0 {
			p.rest()
		}
		p.w, p.h = f.W, f.H
		p.wrong = false
	}
	short := float64(min(f.W, f.H))
	at := func(i int) (point32, bool) {
		q, ok := f.spot(m.Points[i])
		if ok || m.Points[i].Aspect > 0 {
			p.wrong = !ok
		}
		return q, ok
	}
	for i := range p.drop {
		if p.drop[i] {
			p.lift(i)
			p.drop[i] = false
		}
	}
	// The stick keeps its own finger while skills use others.
	r := short * float64(radii[m.Radius]) / 100
	dx, dy, on := vector(f.Keys, r)
	if !on {
		p.lift(0)
	} else if c, ok := at(0); ok {
		if _, down := p.held[0]; !down {
			p.press(0, c)
		} else {
			p.move(0, f.clamp(approach(p.held[0], point32{c.X + dx, c.Y + dy}, r*.6)))
		}
	}
	for i := 5; i < slots; i++ {
		down, was := f.Keys[i], p.prev[i]
		if p.macro(m, f, i, down && !was, at) {
			continue
		}
		if !down && !was {
			continue
		}
		reach := short * float64(m.arg(i)) / 100
		switch kind := m.Kinds[i]; {
		case kind == kindLook:
			if down && !was {
				if p.look == i {
					p.lift(i)
					p.look = 0
				} else if _, ok := at(i); ok {
					if p.look != 0 {
						p.lift(p.look)
					}
					p.look = i
				}
			}
		case !down:
			if _, held := p.held[i]; held && kind == kindAim {
				// Reach the target first; the finger leaves with the next frame.
				if c, ok := at(i); ok {
					p.move(i, f.aim(c, reach))
				}
				p.drop[i] = true
			} else {
				p.lift(i)
			}
		case !was:
			if c, ok := at(i); ok && p.press(i, c) {
				p.due[i] = f.Now.Add(time.Second / time.Duration(2*max(1, m.arg(i))))
			}
		case kind == kindRepeat:
			half := time.Second / time.Duration(2*m.arg(i))
			if f.Now.Before(p.due[i]) {
				break
			}
			if p.due[i] = p.due[i].Add(half); p.due[i].Before(f.Now) {
				p.due[i] = f.Now.Add(half)
			}
			if _, held := p.held[i]; held {
				p.lift(i)
			} else if c, ok := at(i); ok {
				p.press(i, c)
			}
		case kind == kindAim:
			if _, held := p.held[i]; held {
				if c, ok := at(i); ok {
					p.move(i, approach(p.held[i], f.aim(c, reach), reach*.4))
				}
			}
		}
	}
	p.prev = f.Keys
	p.turn(m, f, short)
	p.mouse(f)
	p.pinch(f, short)
	return p.out
}

// macroRun is a macro that is being played. step counts the places, 0 is the spot of the slot.
type macroRun struct {
	on   bool
	step int
	next time.Time
	tape []tapeEvent // what is left of a recorded macro
}

const macroHold = 60 * time.Millisecond

func (p *player) halt(i int) {
	p.lift(i)
	for f := 0; f < maxFingers; f++ {
		p.lift(tapeFinger(i, f))
	}
	p.runs[i] = macroRun{}
}

// macro plays a sequence to its end, also after the key is released. It reports whether i is a macro.
func (p *player) macro(m Mapping, f frame, i int, start bool, at func(int) (point32, bool)) bool {
	r := &p.runs[i]
	if r.on && (!m.On || m.Kinds[i] != kindMacro) {
		p.halt(i)
	}
	if m.Kinds[i] != kindMacro {
		return false
	}
	if start && r.tape != nil {
		// A recording can be long, so the second press stops it.
		p.halt(i)
		return true
	}
	if start && !r.on {
		_, ok := at(i)
		*r = macroRun{on: ok, next: f.Now}
		if ok && m.Tapes[i] != nil {
			r.tape, r.on = m.Tapes[i].events()
		}
	}
	if r.tape != nil {
		p.replay(f, i)
		return true
	}
	if !r.on || f.Now.Before(r.next) {
		return true
	}
	if _, down := p.held[i]; down {
		p.lift(i)
		r.step++
		if r.step <= len(m.Steps[i]) {
			r.next = f.Now.Add(time.Duration(m.Steps[i][r.step-1].Wait) * time.Millisecond)
		}
	} else if s := m.Points[i]; r.step <= len(m.Steps[i]) {
		if r.step > 0 {
			s.X, s.Y = m.Steps[i][r.step-1].X, m.Steps[i][r.step-1].Y
		}
		// Without a free finger the place is tried again with the next frame.
		if c, ok := f.spot(s); ok && p.press(i, c) {
			r.next = f.Now.Add(macroHold)
		}
	}
	if _, down := p.held[i]; !down && r.step > len(m.Steps[i]) {
		*r = macroRun{}
	}
	return true
}

// replay sends the recorded touches whose time has come. They have fingers of their own.
func (p *player) replay(f frame, i int) {
	r := &p.runs[i]
	for len(r.tape) > 0 && !f.Now.Before(r.next.Add(time.Duration(r.tape[0].At)*time.Millisecond)) {
		e := r.tape[0]
		r.tape = r.tape[1:]
		id := tapeFinger(i, e.Finger)
		to := point32{int32(math.Round(float64(e.X) * float64(f.W-1) / tapeWhole)), int32(math.Round(float64(e.Y) * float64(f.H-1) / tapeWhole))}
		switch e.Action {
		case touchDown:
			p.press(id, to)
		case touchMove:
			p.move(id, to)
		case touchUp:
			p.lift(id)
		}
	}
	if len(r.tape) == 0 {
		p.halt(i)
	}
}

// turn drags one finger with the mouse. At the edge of its range it starts again from the spot.
func (p *player) turn(m Mapping, f frame, short float64) {
	if p.look == 0 {
		return
	}
	_, down := p.held[p.look]
	if f.DX == 0 && f.DY == 0 {
		if down && f.Now.Sub(p.lookSeen) > 200*time.Millisecond {
			p.lift(p.look)
		}
		return
	}
	c, ok := f.spot(m.Points[p.look])
	if !ok {
		p.lift(p.look)
		p.look = 0
		return
	}
	p.lookSeen = f.Now
	if !down {
		if !p.press(p.look, c) {
			return
		}
		p.lookX, p.lookY = float64(c.X), float64(c.Y)
	}
	speed := float64(m.arg(p.look)) / 100 * short / 1080
	p.lookX += float64(f.DX) * speed
	p.lookY += float64(f.DY) * speed
	to := point32{int32(math.Round(p.lookX)), int32(math.Round(p.lookY))}
	p.move(p.look, f.clamp(to))
	if math.Hypot(p.lookX-float64(c.X), p.lookY-float64(c.Y)) > short*.3 || f.clamp(to) != to {
		p.lift(p.look)
	}
}

// mouse passes a normal click or drag on as one more finger.
func (p *player) mouse(f frame) {
	start := f.Click && !p.click && f.Inside && p.look == 0
	p.click = f.Click
	if !f.Click || p.look != 0 {
		p.lift(fingerMouse)
		p.lift(fingerMirror)
		return
	}
	c := f.clamp(f.Cursor)
	other := point32{f.W - 1 - c.X, f.H - 1 - c.Y}
	if start && p.press(fingerMouse, c) {
		if f.Both {
			p.press(fingerMirror, other)
		}
		return
	}
	p.move(fingerMouse, c)
	p.move(fingerMirror, other)
}

// pinch plays one wheel step as two fingers around the centre.
func (p *player) pinch(f frame, short float64) {
	if p.zoomDir == 0 {
		if p.queue == 0 {
			return
		}
		p.zoomDir = 1
		if p.queue < 0 {
			p.zoomDir = -1
		}
		p.queue -= p.zoomDir
		p.zoomAt = 0
	}
	if p.zoomAt > 6 {
		p.lift(fingerPinchA)
		p.lift(fingerPinchB)
		p.zoomDir = 0
		return
	}
	d := int32(pinch(f.Zoom, p.zoomDir, p.zoomAt) * short)
	a, b := f.clamp(point32{f.W/2 + d, f.H / 2}), f.clamp(point32{f.W/2 - d, f.H / 2})
	if p.zoomAt == 0 {
		if !p.press(fingerPinchA, a) || !p.press(fingerPinchB, b) {
			p.lift(fingerPinchA)
			p.zoomDir = 0
			return
		}
	} else {
		p.move(fingerPinchA, a)
		p.move(fingerPinchB, b)
	}
	p.zoomAt++
}

// contain returns the part of a cw×ch window that shows an image of w×h.
func contain(cw, ch, w, h int32) rect {
	if int64(cw)*int64(h) > int64(ch)*int64(w) {
		n := int32(int64(ch) * int64(w) / int64(h))
		return rect{(cw - n) / 2, 0, (cw-n)/2 + n, ch}
	}
	n := int32(int64(cw) * int64(h) / int64(w))
	return rect{0, (ch - n) / 2, cw, (ch-n)/2 + n}
}
