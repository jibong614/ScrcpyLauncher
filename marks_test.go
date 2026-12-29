package main

import "testing"

func TestLetterbox(t *testing.T) {
	if x, y, w, h, ok := letterbox(1280, 720, 16./9); !ok || x != 0 || y != 0 || w != 1280 || h != 720 {
		t.Fatal(x, y, w, h, ok)
	}
	if x, y, w, h, ok := letterbox(1600, 720, 16./9); !ok || x != 160 || y != 0 || w != 1280 || h != 720 {
		t.Fatal(x, y, w, h, ok)
	}
	if x, y, w, h, ok := letterbox(1280, 900, 16./9); !ok || x != 0 || y != 90 || w != 1280 || h != 720 {
		t.Fatal(x, y, w, h, ok)
	}
	if _, _, _, _, ok := letterbox(720, 1280, 16./9); ok {
		t.Fatal("rotation")
	}
	if _, _, _, _, ok := letterbox(1280, 720, 0); ok {
		t.Fatal("not placed")
	}
}
func TestKeyMarks(t *testing.T) {
	m := defaults()
	if v := keyMarks(m, 1280, 720); v.N != 0 {
		t.Fatal("nothing placed", v)
	}
	a := 16. / 9
	m.Points[0] = Spot{.2, .7, a}
	m.Points[5] = Spot{.5, .5, a}
	m.Points[6] = Spot{.5, .5, a}
	m.Keys[6] = 0
	v := keyMarks(m, 1600, 720)
	if v.N != 6 || !v.Items[0].Ring || v.Items[1].Label != "W" || v.Items[4].Label != "D" {
		t.Fatal(v)
	}
	if q := v.Items[5]; q.Label != "Q" || q.X != 800 || q.Y != 360 {
		t.Fatal(q)
	}
	if v = keyMarks(m, 720, 1600); v.N != 0 {
		t.Fatal("other orientation", v)
	}
	for i := range m.Points {
		m.Points[i] = Spot{.5, .5, a}
		m.Keys[i] = 1
	}
	if v = keyMarks(m, 1280, 720); v.N != slots {
		t.Fatal("full", v.N)
	}
}
