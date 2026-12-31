package main

import (
	"encoding/binary"
	"errors"
	"math"
	"time"
)

// Tape is a recorded demonstration: every finger with its time. It is part of a layout.
type Tape struct {
	Data []byte // see pack and events
	Time int    // ms
	Taps int
}

const (
	tapeLimit  = 60 * time.Second
	tapeEvents = 6000
	tapeThin   = 12 * time.Millisecond // a finger moves at most this often
	tapeWhole  = 65535                 // positions are parts of the screen
)

type tapeEvent struct {
	At     int // ms from the first touch
	Action byte
	Finger int
	X, Y   uint16
}

// packTape writes the time since the last event, action and finger, and the place unless the finger leaves.
func packTape(list []tapeEvent) *Tape {
	t := &Tape{}
	for _, e := range list {
		t.Data = binary.AppendUvarint(t.Data, uint64(e.At-t.Time))
		t.Data = append(t.Data, e.Action<<4|byte(e.Finger))
		if e.Action != touchUp {
			t.Data = binary.BigEndian.AppendUint16(t.Data, e.X)
			t.Data = binary.BigEndian.AppendUint16(t.Data, e.Y)
		}
		if e.Action == touchDown {
			t.Taps++
		}
		t.Time = e.At
	}
	return t
}

// events reads a tape, which may come from the file of someone else.
func (t *Tape) events() ([]tapeEvent, bool) {
	var list []tapeEvent
	at := uint64(0)
	for b := t.Data; len(b) > 0; {
		d, n := binary.Uvarint(b)
		if n <= 0 || d > uint64(2*tapeLimit.Milliseconds()) || len(b) < n+1 || len(list) >= 2*tapeEvents {
			return nil, false
		}
		at += d
		e := tapeEvent{At: int(at), Action: b[n] >> 4, Finger: int(b[n] & 15)}
		b = b[n+1:]
		if e.Action > touchMove || e.Finger >= maxFingers || at > uint64(2*tapeLimit.Milliseconds()) {
			return nil, false
		}
		if e.Action != touchUp {
			if len(b) < 4 {
				return nil, false
			}
			e.X, e.Y = binary.BigEndian.Uint16(b), binary.BigEndian.Uint16(b[2:])
			b = b[4:]
		}
		list = append(list, e)
	}
	return list, len(list) > 0
}

// scribe writes down the touches that are sent to the phone.
type scribe struct {
	on, full bool // full: a limit was reached or the screen turned
	began    time.Time
	start    time.Time // first touch
	w, h     int32
	ids      map[int]int // finger on the tape
	last     [maxFingers]tapeEvent
	moved    [maxFingers]time.Time
	list     []tapeEvent
}

// begin also takes over the fingers that are down already, for example the stick.
func (s *scribe) begin(held map[int]point32, now time.Time, w, h int32) {
	*s = scribe{on: true, began: now, ids: map[int]int{}}
	var ev []touchEvent
	for id, at := range held {
		ev = append(ev, touchEvent{touchDown, id, at})
	}
	s.add(ev, now, w, h)
}
func (s *scribe) add(ev []touchEvent, now time.Time, w, h int32) {
	if !s.on || s.full || w < 2 || h < 2 {
		return
	}
	if now.Sub(s.began) > 10*time.Minute || !s.start.IsZero() && now.Sub(s.start) > tapeLimit {
		s.full = true
		return
	}
	for _, e := range ev {
		if s.start.IsZero() {
			if e.Action != touchDown {
				continue
			}
			s.start, s.w, s.h = now, w, h
		}
		if s.w != w || s.h != h || len(s.list) >= tapeEvents {
			s.full = true
			return
		}
		f, known := s.ids[e.ID]
		if e.Action == touchDown {
			if known {
				continue
			}
			for f = 0; f < maxFingers && s.taken(f); f++ {
			}
			if f == maxFingers {
				continue
			}
			s.ids[e.ID] = f
		} else if !known {
			continue
		}
		part := func(v, n int32) uint16 {
			return uint16(math.Round(float64(max(0, min(n-1, v))) * tapeWhole / float64(n-1)))
		}
		t := tapeEvent{int(now.Sub(s.start).Milliseconds()), e.Action, f, part(e.At.X, w), part(e.At.Y, h)}
		switch e.Action {
		case touchMove:
			if now.Sub(s.moved[f]) < tapeThin {
				continue
			}
			s.moved[f] = now
		case touchUp:
			// The last short moves may be missing.
			if l := s.last[f]; l.X != t.X || l.Y != t.Y {
				m := t
				m.Action = touchMove
				s.list = append(s.list, m)
			}
			delete(s.ids, e.ID)
		}
		s.last[f] = t
		s.list = append(s.list, t)
	}
}
func (s *scribe) taken(f int) bool {
	for _, v := range s.ids {
		if v == f {
			return true
		}
	}
	return false
}

// draft is a finished tape that waits for its key.
type draft struct {
	Tape *Tape
	Spot Spot // first touch, where the label of the key goes
}

// end returns nil when nothing was touched.
func (s *scribe) end(now time.Time) *draft {
	list := s.list
	if len(list) == 0 {
		*s = scribe{}
		return nil
	}
	at := max(list[len(list)-1].At, min(int(now.Sub(s.start).Milliseconds()), int(tapeLimit.Milliseconds())))
	for f := 0; f < maxFingers; f++ {
		if s.taken(f) {
			list = append(list, tapeEvent{At: at, Action: touchUp, Finger: f})
		}
	}
	d := &draft{packTape(list), Spot{float64(list[0].X) / tapeWhole, float64(list[0].Y) / tapeWhole, float64(s.w) / float64(s.h)}}
	*s = scribe{}
	return d
}

// tapeSlot finds the touch that gets a tape played by key n.
func tapeSlot(m Mapping, n int) (int, error) {
	if n <= 0 || n >= len(names) || codes[n] <= 4 {
		return 0, errors.New("키보드의 영문, 숫자, 방향키, Space, Enter, Tab을 누르세요.")
	}
	free := 0
	for i, k := range m.Keys {
		placed := i < 5 || m.Points[i].Aspect > 0
		if k == n {
			if placed && m.Tapes[i] == nil {
				return 0, errors.New(names[n] + " 키는 이미 쓰고 있습니다. 다른 키를 누르세요.")
			}
			return i, nil
		}
		if !placed && (free == 0 || k == 0 && m.Keys[free] != 0) {
			free = i
		}
	}
	if free == 0 {
		return 0, errors.New("터치 16개를 모두 쓰고 있습니다. 하나를 지운 뒤 다시 누르세요.")
	}
	return free, nil
}

// freeSpot moves the label of a tape away from the keys that are already there. The label does not
// change what the tape does.
func freeSpot(m Mapping, s Spot, own int) Spot {
	short := min(s.Aspect, 1) // in screen heights
	clear := func(p Spot) bool {
		for i, q := range m.Points {
			if i == own || q.Aspect <= 0 || (q.Aspect > 1) != (s.Aspect > 1) {
				continue
			}
			need := .11
			if i == 0 {
				need = float64(radii[m.Radius])/100 + .13
			}
			if math.Hypot((p.X-q.X)*s.Aspect, p.Y-q.Y) < need*short {
				return false
			}
		}
		return true
	}
	if clear(s) {
		return s
	}
	for r := 1; r <= 8; r++ {
		for a := 0; a < 8; a++ {
			sin, cos := math.Sincos(float64(a)*math.Pi/4 - math.Pi/2)
			p := Spot{s.X + cos*float64(r)*.12*short/s.Aspect, s.Y + sin*float64(r)*.12*short, s.Aspect}
			if p.X > .03 && p.X < .97 && p.Y > .05 && p.Y < .95 && clear(p) {
				return p
			}
		}
	}
	return s
}
