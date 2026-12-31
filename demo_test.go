package main

import (
	"math"
	"reflect"
	"testing"
	"time"
)

// rec plays frames and writes them down.
func (r *rig) rec(s *scribe, frames int) {
	for ; frames > 0; frames-- {
		now := r.f.Now
		s.add(r.step(1), now, r.f.W, r.f.H)
	}
}
func TestTape(t *testing.T) {
	r := newRig(t)
	// The stick is down already, then a skill, then a drag with the mouse.
	r.f.Keys[1] = true
	r.step(20)
	var s scribe
	s.begin(r.p.held, r.f.Now, r.f.W, r.f.H)
	r.f.Keys[5] = true
	r.rec(&s, 25)
	r.f.Keys[5] = false
	r.rec(&s, 25)
	r.f.Click, r.f.Inside, r.f.Cursor = true, true, point32{100, 200}
	for i := 0; i < 50; i++ {
		r.f.Cursor.X += 7
		r.rec(&s, 1)
	}
	end := r.f.Cursor
	r.f.Click = false
	r.rec(&s, 5)
	d := s.end(r.f.Now)
	if s.on || d == nil || d.Tape.Taps != 3 || d.Tape.Time < 830 || d.Tape.Time > 850 || len(d.Tape.Data) > 500 {
		t.Fatal(d.Tape)
	}
	if d.Spot.Aspect != wide || d.Spot.X < .1 || d.Spot.X > .2 {
		t.Fatal(d.Spot)
	}
	list, ok := d.Tape.events()
	if !ok || !reflect.DeepEqual(packTape(list), d.Tape) {
		t.Fatal("not the same after reading")
	}

	// Play it on a smaller screen, while the stick is used by hand.
	p := newRig(t)
	p.f.W, p.f.H = 1170, 540
	p.m.Kinds[7], p.m.Tapes[7] = kindMacro, d.Tape
	p.m.Points[7] = d.Spot
	p.f.Keys[7], p.f.Keys[4] = true, true
	var all []touchEvent
	first, last := 0, 0
	for i := 0; i < 150; i++ {
		ev := p.step(1)
		for _, e := range ev {
			if e.ID >= 1000 {
				if len(all) == 0 {
					first = i
				}
				last = i
				all = append(all, e)
			}
		}
		p.f.Keys[7] = false
	}
	if ms := (last - first) * 8; ms < d.Tape.Time-10 || ms > d.Tape.Time+20 {
		t.Fatal("time", ms, d.Tape.Time)
	}
	downs, ups := 0, 0
	var at point32
	for _, e := range all {
		if e.Action == touchDown {
			downs++
		}
		if e.Action == touchUp {
			ups++
			if e.At.Y < 150 {
				at = e.At
			}
		}
	}
	if downs != 3 || ups != 3 || at.X < end.X/2-2 || at.X > end.X/2+2 {
		t.Fatal(downs, ups, at, end)
	}
	if _, on := p.p.held[0]; !on || p.p.runs[7].on {
		t.Fatal("stick or run")
	}

	// The second press stops it, and so does a pause.
	for _, stop := range []func(){func() { p.f.Keys[7] = true }, func() { p.m.On = false }, func() { p.m.Kinds[7] = kindTap }} {
		p.f.Keys = [slots]bool{}
		p.step(2)
		p.f.Keys[7] = true
		p.step(5)
		p.f.Keys[7] = false
		p.step(3)
		if len(p.p.held) == 0 {
			t.Fatal("not playing")
		}
		stop()
		p.step(1)
		p.f.Keys[7] = false
		p.step(1)
		if len(p.p.held) != 0 || p.p.runs[7].on {
			t.Fatal("still playing", p.p.held)
		}
		p.m.On, p.m.Kinds[7] = true, kindMacro
	}
}
func TestTapeLimits(t *testing.T) {
	var s scribe
	now := time.Unix(100, 0)
	s.begin(nil, now, 2340, 1080)
	s.add([]touchEvent{{touchMove, 3, point32{5, 5}}, {touchUp, 3, point32{5, 5}}}, now, 2340, 1080)
	if s.end(now) != nil {
		t.Fatal("nothing was touched")
	}
	s.begin(nil, now, 2340, 1080)
	now = now.Add(5 * time.Second) // waiting before the first touch does not count
	s.add([]touchEvent{{touchDown, 3, point32{5, 5}}}, now, 2340, 1080)
	s.add([]touchEvent{{touchMove, 3, point32{9, 9}}}, now.Add(time.Second), 1080, 2340)
	if !s.full {
		t.Fatal("turned")
	}
	if d := s.end(now.Add(2 * time.Second)); d.Tape.Time != 2000 || d.Tape.Taps != 1 {
		t.Fatal(d.Tape)
	}
	s.begin(nil, now, 2340, 1080)
	s.add([]touchEvent{{touchDown, 3, point32{5, 5}}}, now, 2340, 1080)
	s.add(nil, now.Add(tapeLimit+time.Second), 2340, 1080)
	if d := s.end(now.Add(2 * tapeLimit)); !reflect.DeepEqual(d.Tape.Time, 60000) {
		t.Fatal(d.Tape)
	}
	for _, b := range [][]byte{nil, {0}, {0, 0x30}, {0, 0x0f, 0, 0, 0, 0}, {0, 0, 1, 2}, {0xff, 0xff, 0xff, 0xff, 0x7f, 0x10}, {0x80}} {
		if _, ok := (&Tape{Data: b}).events(); ok {
			t.Fatal("accepted", b)
		}
		m := defaults()
		if m.Tapes[9] = (&Tape{Data: b}); m.valid() {
			t.Fatal("valid", b)
		}
	}
}
func TestTapeSlot(t *testing.T) {
	m := testMap() // stick and Q, E, R are placed
	n := func(s string) int {
		for i, v := range names {
			if v == s {
				return i
			}
		}
		t.Fatal(s)
		return 0
	}
	for k, want := range map[string]int{"G": 13, "F": 8, "W": 0, "Q": 0, "우클릭": 0, "미지정": 0} {
		if i, e := tapeSlot(m, n(k)); i != want || (e == nil) != (want > 0) {
			t.Error(k, i, e)
		}
	}
	m.Tapes[5] = &Tape{}
	if i, e := tapeSlot(m, n("Q")); i != 5 || e != nil {
		t.Fatal("a tape is replaced", i, e)
	}
	for i := range m.Points {
		m.Points[i] = Spot{.5, .5, wide}
	}
	if _, e := tapeSlot(m, n("G")); e == nil {
		t.Fatal("full")
	}
}
func TestFreeSpot(t *testing.T) {
	m := testMap()
	for _, s := range []Spot{m.Points[0], m.Points[5], {.4, .2, wide}, {.4, .2, 1 / wide}} {
		p := freeSpot(m, s, 9)
		for i, q := range m.Points {
			if d := math.Hypot((p.X-q.X)*wide, p.Y-q.Y); q.Aspect > 0 && s.Aspect > 1 && d < .1 {
				t.Error(i, s, p, d)
			}
		}
		if s.X == .4 && p != s || p.Aspect != s.Aspect {
			t.Error("moved", s, p)
		}
	}
}
