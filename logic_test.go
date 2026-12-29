package main

import "testing"

func TestMap(t *testing.T) {
	m := defaults()
	if !m.On || codes[m.Keys[1]] != 87 || codes[m.Keys[5]] != 81 {
		t.Fatal(m)
	}
	x, y, ok := (Spot{.5, .5, 16. / 9}).coord(1280, 720)
	if x != 640 || y != 360 || !ok {
		t.Fatal(x, y)
	}
	if _, _, ok = (Spot{.5, .5, 16. / 9}).coord(720, 1280); ok {
		t.Fatal("rotation")
	}
	// 3% off: must be corrected, and the corrected size must be accepted.
	if !offAspect(1318, 720, 16./9) || offAspect(1280, 720, 16./9) {
		t.Fatal("aspect limit")
	}
	if _, _, ok = (Spot{.5, .5, 16. / 9}).coord(1318, 720); ok {
		t.Fatal("uncorrected aspect")
	}
	var keys [slots]bool
	keys[1] = true
	keys[4] = true
	if x, y, ok = vector(keys, 100); !ok || x != 71 || y != -71 {
		t.Fatal(x, y)
	}
	if fpsLine([]byte("INFO: 60 fps\nINFO: 37 fps (+2 frames skipped)\n")) != "미러링   37 FPS     건너뜀 2 프레임" {
		t.Fatal("fps")
	}
}
