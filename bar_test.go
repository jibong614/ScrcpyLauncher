package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestToolbarFit(t *testing.T) {
	for _, work := range []rect{{0, 0, 1920, 1040}, {-1280, 0, 0, 680}, {0, 0, 1080, 550}, {0, 0, 900, 420}} {
		for _, unit := range []int32{50, 62, 75, 80} {
			for _, fold := range []bool{false, true} {
				for _, monitor := range []bool{false, true} {
					for _, choice := range [][]int{nil, {}, {13}, {13, 18, 5, 6}} {
						for _, win := range []rect{{20, 20, 790, 670}, {110, 450, 1900, 1000}, work, {-1060, 500, -10, 1280}} {
							ids := barIDs(choice)
							l := dock(win, work, unit, fold, monitor, int32(len(ids)))
							if l.X < work.L || l.Y < work.T || l.X+l.W > work.R || l.Y+l.H > work.B || l.Cell < 20 {
								t.Fatal(work, l)
							}
							n := len(ids)
							if fold {
								n = 1
							}
							for i := 0; i < n; i++ {
								x, y := l.place(int32(i))
								if y+l.Cell > l.H || y < l.Header || l.hit(x+l.W/l.Columns/2, y+l.Cell/2, len(ids)) != i {
									t.Fatal(i, x, y, l)
								}
							}
							// The navigation buttons end where the strip ends.
							if _, y := l.place(int32(n - 1)); y+l.Cell != l.H {
								t.Fatal("bottom", l)
							}
							if l.hit(-1, 0, n) != -1 || l.hit(0, l.H, n) != -1 || l.hit(l.W, 0, n) != -1 {
								t.Fatal("bounds")
							}
						}
					}
				}
			}
		}
	}
	r := rect{0, 0, 1920, 1080}
	n := int32(buttons)
	if dock(rect{100, 40, 800, 690}, r, 50, false, true, n).X != 800 || dock(rect{400, 20, 1920, 900}, r, 50, false, true, n).X != 350 {
		t.Fatal("edge")
	}
	if l := dock(rect{100, 40, 560, 1050}, r, 50, false, true, n); l.Y != 40 || l.H != 1010 || l.hit(5, 500, buttons) == -2 {
		t.Fatal("as high as the window", l)
	}
}
func TestBarChoice(t *testing.T) {
	ids := barIDs(nil)
	seen := map[int]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	if len(ids) != buttons || len(seen) != buttons || !validBar(barOrder) || !validBar(nil) {
		t.Fatal(ids)
	}
	for _, bad := range [][]int{{0}, {1}, {2}, {3}, {13, 13}, {-1}, {20}} {
		if validBar(bad) {
			t.Fatal(bad)
		}
	}
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "flip6.json"), []byte(`{"Bar":[13,18],"Theme":"light"}`), 0600)
	if c := load(d); len(barIDs(c.Bar)) != 6 || c.Theme != "light" {
		t.Fatal(c.Bar, c.Theme)
	}
	c := baseConfig()
	a := strings.Join(c.tapeArgs("x.mkv"), " ")
	if c.Theme != "dark" || !strings.Contains(a, "--no-control") || !strings.HasSuffix(a, "--record=x.mkv") || strings.Contains(a, "--no-audio ") {
		t.Fatal(a)
	}
}
func TestPhone(t *testing.T) {
	s := "  level: 76\r\n  temperature: 330\r\nThermal Status: 1\r\n Temperature{mValue=46.3, mType=0, mName=AP, mStatus=0}"
	if v := parseHealth(s, "USB123"); v != (health{"76%", "33°", "46°", "1", "USB"}) {
		t.Fatal(v)
	}
	if v := parseHealth("", "192.168.1.8:5555"); v.ap != "—" || v.route != "Wi-Fi" {
		t.Fatal(v)
	}
}
func TestUpgrade(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "flip5.json"), []byte(`{"Size":1600,"Rate":8,"Step":10,"Map":{"On":true}}`), 0600)
	c := load(d)
	if !c.Toolbar || !c.Monitor || !c.Map.On || c.Size != 1600 {
		t.Fatal(c)
	}
	os.WriteFile(filepath.Join(d, "flip6.json"), []byte(`{"Toolbar":false,"Rate":12}`), 0600)
	if c = load(d); c.Toolbar || c.Rate != 12 {
		t.Fatal(c)
	}
}
