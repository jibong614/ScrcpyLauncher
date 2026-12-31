package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type rect struct{ L, T, R, B int32 }

// layout is the toolbar strip. The first Top cells are at the top, the navigation cells at the bottom.
type layout struct{ X, Y, W, H, Header, Cell, Columns, Top int32 }

// Button numbers are saved in Config.Bar, so they never change.
const (
	btnFold     = 0
	btnBack     = 1
	btnHome     = 2
	btnApps     = 3
	btnShot     = 13
	btnSettings = 15
	btnRecord   = 18
	btnDemo     = 19
	buttons     = 20
)

// barNav stays at the bottom of the strip, where the hand expects it.
var barNav = []int{btnBack, btnHome, btnApps}

// barOrder is the default order. Buttons of one group stand together between two lines.
var barOrder = []int{btnRecord, btnShot, 11, btnDemo, 17, 16, 12, 5, 6, 7, 9, 10, 14, 4, 8, btnSettings}
var barGroup = map[int]int{btnFold: 0, btnRecord: 1, btnShot: 1, 11: 2, btnDemo: 2, 17: 2, 16: 2, 12: 2, 5: 3, 6: 3, 7: 3, 9: 4, 10: 4, 14: 4, 4: 5, 8: 5, btnSettings: 5}

// barIDs lists the button of every cell. A nil choice means the default.
func barIDs(choice []int) []int {
	if choice == nil {
		choice = barOrder
	}
	return append(append([]int{btnFold}, choice...), barNav...)
}

// validBar accepts every movable button at most once.
func validBar(choice []int) bool {
	seen := map[int]bool{}
	for _, id := range choice {
		if barGroup[id] == 0 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// dock keeps the strip outside the image whenever either monitor edge has enough room.
// The strip is as high as the window, so the navigation buttons sit at its lower end.
func dock(r, work rect, unit int32, folded, metrics bool, cells int32) layout {
	width, height := work.R-work.L, work.B-work.T
	unit = min(unit, width, height)
	cols := int32(1)
	header := unit * 3 / 5
	if metrics {
		header = unit * 2
	}
	nav := int32(len(barNav))
	top := cells - nav
	if height < header+cells*unit*62/100 {
		cols = 2
	}
	rows := (top+cols-1)/cols + (nav+cols-1)/cols
	cell := min(unit*4/5, (height-header)/rows)
	if folded {
		header = 0
		cell = unit
		cols = 1
		rows = 1
		top = 1
	}
	w := unit * cols
	h := rows*cell + header
	if !folded {
		h = max(h, min(height, r.B-r.T))
	}
	x := r.R
	if x+w > work.R {
		if r.L-w >= work.L {
			x = r.L - w
		} else {
			x = work.R - w
		}
	}
	y := r.T
	return layout{max(work.L, min(x, work.R-w)), max(work.T, min(y, work.B-h)), w, h, header, cell, cols, top}
}

// place returns the upper left corner of cell i, relative to the strip.
func (l layout) place(i int32) (int32, int32) {
	w, y := l.W/l.Columns, l.Header
	if i >= l.Top {
		i -= l.Top
		y = l.H - (int32(len(barNav))+l.Columns-1)/l.Columns*l.Cell
	}
	return i % l.Columns * w, y + i/l.Columns*l.Cell
}

// hit returns the cell at a point, -2 for the numbers at the top and -1 for nothing.
func (l layout) hit(x, y int32, cells int) int {
	if x < 0 || y < 0 || x >= l.W || y >= l.H {
		return -1
	}
	if y < l.Header {
		return -2
	}
	for i := 0; i < cells; i++ {
		if a, b := l.place(int32(i)); x >= a && x < a+l.W/l.Columns && y >= b && y < b+l.Cell {
			return i
		}
	}
	return -1
}

var levelRE = regexp.MustCompile(`(?m)^\s*level:\s*(\d+)`)
var tempRE = regexp.MustCompile(`(?m)^\s*temperature:\s*(-?\d+)`)
var apRE = regexp.MustCompile(`mValue=(-?\d+(?:\.\d+)?),[^}\n]*mName=AP[,}]`)
var thermalRE = regexp.MustCompile(`(?m)^\s*Thermal Status:\s*(\d+)`)

type health struct{ battery, batTemp, ap, level, route string }

func metric(re *regexp.Regexp, s string, div float64, suffix string) string {
	a := re.FindStringSubmatch(s)
	if len(a) < 2 {
		return "—"
	}
	n, e := strconv.ParseFloat(a[1], 64)
	if e != nil {
		return "—"
	}
	return fmt.Sprintf("%.0f%s", n/div, suffix)
}
func parseHealth(s, id string) health {
	route := "USB"
	if isWifi(id) {
		route = "Wi-Fi"
	} else if strings.HasPrefix(id, "emulator-") {
		route = "AVD"
	}
	return health{metric(levelRE, s, 1, "%"), metric(tempRE, s, 10, "°"), metric(apRE, s, 1, "°"), metric(thermalRE, s, 1, ""), route}
}
func (h health) label() string {
	if h.route == "" {
		return ""
	}
	return fmt.Sprintf("%s  ·  %s  ·  배터리 %s  ·  AP %s  ·  발열 단계 %s", h.route, h.battery, h.batTemp, h.ap, h.level)
}
