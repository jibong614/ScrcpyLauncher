package main

import "testing"

func TestDevices(t *testing.T) {
	d := devices("List of devices attached\r\nABC device product:p model:SM_F700N transport_id:2\nDEF device model:SM_F936N\nA1 unauthorized\nB1 offline\n10.0.0.1:5555 device model:Pixel_7\n")
	if len(d) != 5 || d[0].Model != "SM-F700N" || d[1].Model != "SM-F936N" || d[2].Status != "unauthorized" || d[4].Model != "Pixel 7" {
		t.Fatal(d)
	}
}
func TestLandscape(t *testing.T) {
	if v, ok := landscape("  Display: mDisplayId=0\n    init=1080x2640 420dpi cur=2640x1080 app=2520x1080 rng=1080x997-2640x2557\n"); !v || !ok {
		t.Fatal("landscape")
	}
	if v, ok := landscape("init=1080x2640 420dpi cur=1080x2640 app=1080x2520"); v || !ok {
		t.Fatal("portrait")
	}
	if _, ok := landscape(""); ok {
		t.Fatal("empty")
	}
}
func TestRefused(t *testing.T) {
	if !refused("Error: java.lang.NumberFormatException: For input string") || !refused("Game mode: 2 not supported by "+pkg) || refused("Set custom mode intervention config for user `0` in game `"+pkg+"` as: `downscaling-ratio: 0.8;fps-override: null`") || refused("") {
		t.Fatal("game command result")
	}
}
func TestScreenSize(t *testing.T) {
	s := "  Display: mDisplayId=5\n    init=1024x472 cur=1024x472 app=1024x472\n  Display: mDisplayId=0 (organized)\n    init=1080x2340 420dpi cur=2340x1080 app=2340x1080\n  Display: mDisplayId=10\n cur=9x9"
	if p, ok := screenSize(s); !ok || p != (point32{2340, 1080}) {
		t.Fatal("the virtual display of scrcpy was taken", p, ok)
	}
	if p, ok := screenSize("cur=1080x2340"); !ok || p != (point32{1080, 2340}) {
		t.Fatal(p, ok)
	}
	if _, ok := screenSize("cur=0x0"); ok {
		t.Fatal("empty")
	}
}
