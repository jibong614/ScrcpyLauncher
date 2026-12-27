package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToolbarFit(t *testing.T) {
	for _, work := range []rect{{0, 0, 1920, 1040}, {-1280, 0, 0, 680}, {0, 0, 1080, 550}, {0, 0, 900, 420}} {
		for _, unit := range []int32{50, 62, 75, 80} {
			for _, fold := range []bool{false, true} {
				for _, monitor := range []bool{false, true} {
					for _, win := range []rect{{20, 20, 790, 670}, {110, 450, 1900, 1000}, work, {-1060, 500, -10, 1280}} {
						l := dock(win, work, unit, fold, monitor)
						if l.X < work.L || l.Y < work.T || l.X+l.W > work.R || l.Y+l.H > work.B || l.Cell < 20 {
							t.Fatal(work, l)
						}
						n := buttons
						if fold {
							n = 1
						}
						for i := 0; i < n; i++ {
							x := (int32(i)%l.Columns)*(l.W/l.Columns) + l.W/l.Columns/2
							y := l.Header + int32(i)/l.Columns*l.Cell + l.Cell/2
							if l.hit(x, y) != i {
								t.Fatal(i, l)
							}
						}
						if l.hit(-1, 0) != -1 || l.hit(0, l.H) != -1 || l.hit(l.W, 0) != -1 {
							t.Fatal("bounds")
						}
					}
				}
			}
		}
	}
	r := rect{0, 0, 1920, 1080}
	if dock(rect{100, 40, 800, 690}, r, 50, false, true).X != 800 || dock(rect{400, 20, 1920, 900}, r, 50, false, true).X != 350 {
		t.Fatal("edge")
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
