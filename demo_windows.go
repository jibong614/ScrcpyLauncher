package main

import (
	"encoding/json"
	"fmt"
	"time"
)

// state.Demo
const (
	demoOff = iota
	demoOn  // touches are written down
	demoKey // the next key plays the tape
)

const codeF7, codeEsc = 118, 27

// demoPress is the toolbar button; the input loop answers it like F7.
var demoPress = make(chan struct{}, 1)

// recorder makes a tape out of what the player does. Only the input loop uses it.
type recorder struct {
	s      scribe
	d      *draft
	f7     bool
	down   []bool // keys as seen in the last frame; nil after a change of window
	esc    bool
	choice int // code of the chosen key until it is released
}

// quiet: keys do not touch the phone while one of them is being chosen.
func (r *recorder) quiet() bool { return r.d != nil || r.choice != 0 }
func setDemo(v int) {
	mu.Lock()
	state.Demo = v
	mu.Unlock()
}
func (r *recorder) reset() {
	if r.s.on || r.quiet() {
		setDemo(demoOff)
	}
	r.s, r.d, r.choice = scribe{}, nil, 0
}

// pressed reports F7 or the toolbar button.
func (r *recorder) pressed() bool {
	f := key(codeF7)
	hit := f && !r.f7
	r.f7 = f
	select {
	case <-demoPress:
		hit = true
	default:
	}
	return hit
}
func (r *recorder) toggle(g *gamer, ready bool) {
	switch {
	case r.d != nil:
		r.drop()
	case r.s.on:
		r.finish("")
	case !ready:
		note("키매핑을 켜고 일시정지를 푼 뒤 조작을 녹화하세요.")
	default:
		r.s.begin(g.p.held, time.Now(), g.size.X, g.size.Y)
		setDemo(demoOn)
		note("조작 녹화 시작 • F7을 다시 누르면 끝납니다.")
	}
}
func (r *recorder) drop() {
	r.reset()
	note("녹화한 조작을 버렸습니다.")
}
func (r *recorder) finish(why string) {
	r.d = r.s.end(time.Now())
	r.down = nil
	if r.d == nil {
		setDemo(demoOff)
		note("녹화한 조작이 없습니다. 녹화를 켜고 게임을 조작한 뒤 끝내세요.")
		return
	}
	setDemo(demoKey)
	note(fmt.Sprintf("%s%.1f초 녹화 • 재생할 키를 누르세요.", why, float64(r.d.Tape.Time)/1000))
}

// watch ends a tape that is full and waits for the key. It runs while the mirroring window is in front.
func (r *recorder) watch(c Config) {
	if r.s.full {
		r.finish("녹화를 끝냈습니다. ")
	}
	if r.choice != 0 {
		if !key(r.choice) {
			r.choice = 0
		}
		return
	}
	if r.d == nil {
		return
	}
	esc, first := key(codeEsc), r.down == nil
	if first {
		r.down = make([]bool, len(codes))
	}
	hit := 0
	for n, code := range codes {
		on := code > 4 && key(code)
		if on && !r.down[n] {
			hit = n
		}
		r.down[n] = on
	}
	out := esc && !r.esc
	r.esc = esc
	switch {
	case first:
	case out:
		r.drop()
	case hit != 0:
		i, e := tapeSlot(c.Map, hit)
		if e != nil {
			note(e.Error())
			return
		}
		t, _ := json.Marshal(r.d.Tape)
		s, _ := json.Marshal(freeSpot(c.Map, r.d.Spot, i))
		// The page owns the layouts, so it adds the tape and saves.
		evalPage(fmt.Sprintf("addTape(%d,%d,%d,%s,%s)", c.Layout, i, hit, s, t))
		note(fmt.Sprintf("%s 키에 %.1f초짜리 조작을 넣었습니다.", names[hit], float64(r.d.Tape.Time)/1000))
		r.d, r.choice = nil, codes[hit]
		setDemo(demoOff)
	}
}
