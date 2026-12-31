package main

import (
	"bytes"
	"testing"
	"time"
)

const wide = 2340. / 1080

func testMap() Mapping {
	m := defaults()
	m.Points[0] = Spot{.15, .7, wide}
	m.Points[5] = Spot{.9, .8, wide}
	m.Points[6] = Spot{.8, .6, wide}
	m.Points[7] = Spot{.5, .5, wide}
	return m
}

type rig struct {
	t *testing.T
	p player
	m Mapping
	f frame
}

func newRig(t *testing.T) *rig {
	return &rig{t: t, m: testMap(), f: frame{Now: time.Unix(100, 0), W: 2340, H: 1080, Zoom: 10}}
}

// step plays n frames and checks that the events form complete touches.
func (r *rig) step(n int) (all []touchEvent) {
	for ; n > 0; n-- {
		before := map[int]bool{}
		for id := range r.p.held {
			before[id] = true
		}
		ev := r.p.play(r.m, r.f)
		for _, e := range ev {
			if (e.Action == touchDown) == before[e.ID] {
				r.t.Fatal("broken touch", e)
			}
			if e.Action != touchUp && (e.At.X < 0 || e.At.Y < 0 || e.At.X >= r.f.W || e.At.Y >= r.f.H) {
				r.t.Fatal("outside", e)
			}
			before[e.ID] = e.Action != touchUp
		}
		if len(r.p.held) > maxFingers {
			r.t.Fatal("too many fingers")
		}
		all = append(all, ev...)
		r.f.Now = r.f.Now.Add(8 * time.Millisecond)
		r.f.DX, r.f.DY = 0, 0
	}
	return
}
func count(ev []touchEvent, action byte, id int) (n int) {
	for _, e := range ev {
		if e.Action == action && e.ID == id {
			n++
		}
	}
	return
}
func TestMoveWhileUsingSkills(t *testing.T) {
	r := newRig(t)
	r.f.Keys[1], r.f.Keys[4] = true, true
	r.step(6)
	stick := r.p.held[0]
	if stick.X <= 351 || stick.Y >= 755 {
		t.Fatal("stick", stick)
	}
	r.f.Keys[5] = true
	r.step(1)
	r.f.Keys[6] = true
	r.f.Click, r.f.Inside, r.f.Cursor = true, true, point32{1200, 300}
	r.step(3)
	if len(r.p.held) != 4 || r.p.held[0] != stick || r.p.held[5] != (point32{2105, 863}) || r.p.held[fingerMouse] != (point32{1200, 300}) {
		t.Fatal(r.p.held)
	}
	r.f.Keys[5] = false
	if ev := r.step(1); len(ev) != 1 || ev[0].Action != touchUp || ev[0].ID != 5 {
		t.Fatal("only the skill is released", ev)
	}
	if ev := r.p.rest(); len(ev) != 3 || len(r.p.held) != 0 {
		t.Fatal("rest", ev)
	}
}
func TestRepeat(t *testing.T) {
	r := newRig(t)
	r.m.Kinds[5], r.m.Args[5] = kindRepeat, 10
	r.f.Keys[5], r.f.Keys[1] = true, true
	ev := r.step(125) // one second
	if n := count(ev, touchDown, 5); n < 9 || n > 11 {
		t.Fatal("presses", n)
	}
	if count(ev, touchDown, 0) != 1 || count(ev, touchUp, 0) != 0 {
		t.Fatal("the stick must stay down")
	}
	r.f.Keys[5] = false
	r.step(1)
	if _, on := r.p.held[5]; on {
		t.Fatal("still pressed")
	}
}
func TestAim(t *testing.T) {
	r := newRig(t)
	r.m.Kinds[5], r.m.Args[5] = kindAim, 10
	r.f.Keys[5], r.f.Cursor = true, point32{1170, 0} // straight up
	r.step(8)
	if p := r.p.held[5]; p.X != 2105 || p.Y != 863-108 {
		t.Fatal(p)
	}
	r.f.Cursor = point32{0, 540} // left
	r.f.Keys[5] = false
	ev := r.step(1)
	if len(ev) != 1 || ev[0].Action != touchMove || ev[0].At != (point32{2105 - 108, 863}) {
		t.Fatal("the last direction counts", ev)
	}
	if ev = r.step(1); len(ev) != 1 || ev[0].Action != touchUp {
		t.Fatal(ev)
	}
	// A very short press still aims, and pressing again at once is a new touch.
	r.f.Keys[5] = true
	r.step(1)
	r.f.Keys[5] = false
	r.step(1)
	r.f.Keys[5] = true
	if ev = r.step(1); count(ev, touchUp, 5) != 1 || count(ev, touchDown, 5) != 1 {
		t.Fatal(ev)
	}
}
func TestLook(t *testing.T) {
	r := newRig(t)
	r.m.Kinds[7] = kindLook
	r.f.Keys[7] = true
	r.step(3)
	r.f.Keys[7] = false
	r.step(1)
	if r.p.look != 7 || len(r.p.held) != 0 {
		t.Fatal("on", r.p.look, r.p.held)
	}
	r.f.Click, r.f.Inside = true, true
	r.f.DX = 50
	if ev := r.step(1); len(ev) != 2 || ev[1].At.X-ev[0].At.X != 50 {
		t.Fatal("drag without a click", ev)
	}
	var all []touchEvent
	for i := 0; i < 40; i++ {
		r.f.DX = 30
		all = append(all, r.step(1)...)
	}
	if count(all, touchDown, 7) < 2 {
		t.Fatal("must start again at the edge")
	}
	r.step(40)
	if len(r.p.held) != 0 {
		t.Fatal("idle finger", r.p.held)
	}
	r.f.Keys[7] = true
	r.step(1)
	if r.p.look != 0 {
		t.Fatal("off")
	}
}
func TestZoomAndMirror(t *testing.T) {
	r := newRig(t)
	r.p.queue = 2
	r.f.Keys[1] = true
	ev := r.step(20)
	if count(ev, touchDown, fingerPinchA) != 2 || count(ev, touchUp, fingerPinchB) != 2 || r.p.queue != 0 {
		t.Fatal(ev)
	}
	if _, on := r.p.held[0]; !on {
		t.Fatal("zoom must not stop the stick")
	}
	r.f.Click, r.f.Inside, r.f.Both, r.f.Cursor = true, true, true, point32{100, 200}
	r.step(2)
	if r.p.held[fingerMirror] != (point32{2239, 879}) {
		t.Fatal(r.p.held)
	}
}
func TestLimits(t *testing.T) {
	r := newRig(t)
	for i := range r.f.Keys {
		r.f.Keys[i] = i != 3 && i != 2
		r.m.Points[i] = Spot{.5, .5, wide}
	}
	r.step(5) // step checks the ten fingers
	if len(r.p.held) != maxFingers {
		t.Fatal(len(r.p.held))
	}
	// Rotation: everything is lifted and spots of the other orientation are reported.
	r.f.W, r.f.H = 1080, 2340
	r.step(2)
	if len(r.p.held) != 0 || !r.p.wrong {
		t.Fatal("rotation", r.p.held)
	}
	// A click that starts outside, such as on the title bar, never becomes a touch.
	r = newRig(t)
	r.f.Click = true
	r.step(1)
	r.f.Inside = true
	if ev := r.step(3); len(ev) != 0 {
		t.Fatal(ev)
	}
}
func TestArg(t *testing.T) {
	m := defaults()
	for k := range argLimits {
		m.Kinds[5] = k
		for v, want := range map[int]int{0: argLimits[k][2], 1000: argLimits[k][1], 1: argLimits[k][0]} {
			if m.Args[5] = v; m.arg(5) != want {
				t.Fatal(k, v, m.arg(5))
			}
		}
	}
}
func TestWireFormat(t *testing.T) {
	b := appendTouch(nil, touchEvent{touchDown, 5, point32{300, 1800}}, 1080, 2340)
	want := []byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 5, 0, 0, 1, 44, 0, 0, 7, 8, 4, 56, 9, 36, 255, 255, 0, 0, 0, 0, 0, 0, 0, 0}
	if !bytes.Equal(b, want) {
		t.Fatal(b)
	}
	if b = appendTouch(nil, touchEvent{Action: touchUp}, 1, 1); b[22] != 0 {
		t.Fatal("pressure")
	}
	if b = appendScroll(nil, point32{}, 1, 1, -1); len(b) != 21 || b[15] != 0xf8 || b[16] != 0 {
		t.Fatal(b)
	}
	if b = appendKey(nil, 3); len(b) != 28 || b[5] != 3 || b[15] != 1 {
		t.Fatal(b)
	}
}
func TestContain(t *testing.T) {
	if r := contain(1920, 1080, 1080, 2340); r != (rect{711, 0, 1209, 1080}) {
		t.Fatal(r)
	}
	if r := contain(1000, 1000, 2340, 1080); r.L != 0 || r.R != 1000 || r.B-r.T != 461 {
		t.Fatal(r)
	}
}

// taps returns the places and times of the touches of one finger.
func (r *rig) taps(frames, id int) (at []point32, when []int) {
	t0 := r.f.Now
	for i := 0; i < frames; i++ {
		now := r.f.Now
		for _, e := range r.step(1) {
			if e.ID == id && e.Action == touchDown {
				at = append(at, e.At)
				when = append(when, int(now.Sub(t0).Milliseconds()))
			}
		}
	}
	return
}
func TestMacro(t *testing.T) {
	r := newRig(t)
	r.m.Kinds[6] = kindMacro
	r.m.Steps[6] = []Step{{.5, .5, 300}, {0, 1, 0}}
	r.f.Keys[1], r.f.Keys[6] = true, true
	r.step(1)
	r.f.Keys[6] = false // a short press is enough
	r.p.rest()
	r.f.Keys[1], r.f.Keys[6] = true, true
	r.p.prev = [slots]bool{}
	at, when := r.taps(100, 6)
	if len(at) != 3 || at[1] != (point32{1170, 540}) || at[2] != (point32{0, 1079}) {
		t.Fatal(at)
	}
	if d := when[1] - when[0]; d < 355 || d > 385 {
		t.Fatal(when)
	}
	if d := when[2] - when[1]; d < 60 || d > 85 {
		t.Fatal(when)
	}
	if _, on := r.p.held[0]; !on {
		t.Fatal("the stick has to stay down")
	}
	if at, _ = r.taps(100, 6); len(at) != 0 {
		t.Fatal("a held key plays once", at)
	}
	// Pressing again while it plays does nothing; pausing ends it.
	r.f.Keys[6] = false
	r.step(1)
	r.f.Keys[6] = true
	r.step(1)
	r.f.Keys[6] = false
	r.step(1)
	r.f.Keys[6] = true
	if at, _ = r.taps(100, 6); len(at) != 2 {
		t.Fatal(at)
	}
	r.f.Keys = [slots]bool{}
	r.step(1)
	r.f.Keys[6] = true
	r.step(1)
	r.m.On = false
	r.f.Keys = [slots]bool{}
	if ev := r.step(1); count(ev, touchUp, 6) != 1 || len(r.p.held) != 0 {
		t.Fatal(ev)
	}
	r.m.On = true
	if at, _ = r.taps(100, 6); len(at) != 0 {
		t.Fatal(at)
	}
	// Changed while playing: to a plain touch, and to fewer places.
	r.f.Keys[6] = true
	r.step(1)
	r.f.Keys[6] = false
	r.m.Kinds[6] = kindTap
	r.step(1)
	if len(r.p.held) != 0 {
		t.Fatal("stuck finger")
	}
	r.m.Kinds[6] = kindMacro
	r.f.Keys[6] = true
	r.step(20)
	r.m.Steps[6] = nil
	r.f.Keys[6] = false
	r.step(100)
	if len(r.p.held) != 0 || r.p.runs[6].on {
		t.Fatal("stuck macro")
	}
}
