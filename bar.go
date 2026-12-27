package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type rect struct{ L, T, R, B int32 }
type layout struct{ X, Y, W, H, Header, Cell, Columns int32 }

const buttons = 18

// Keep the strip outside the image whenever either monitor edge has enough room.
func dock(r, work rect, unit int32, folded, metrics bool) layout {
	width, height := work.R-work.L, work.B-work.T
	unit = min(unit, width, height)
	cols := int32(1)
	header := int32(0)
	if metrics {
		header = unit * 2
	} else {
		header = unit * 3 / 5
	}
	if height < header+buttons*unit*62/100 {
		cols = 2
	}
	rows := (buttons + cols - 1) / cols
	cell := min(unit*4/5, (height-header)/rows)
	if folded {
		header = 0
		cell = unit
		cols = 1
		rows = 1
	}
	w := unit * cols
	h := rows*cell + header
	x := r.R
	if x+w > work.R {
		if r.L-w >= work.L {
			x = r.L - w
		} else {
			x = work.R - w
		}
	}
	y := r.T
	return layout{max(work.L, min(x, work.R-w)), max(work.T, min(y, work.B-h)), w, h, header, cell, cols}
}
func (l layout) hit(x, y int32) int {
	if x < 0 || y < 0 || x >= l.W || y >= l.H {
		return -1
	}
	if y < l.Header {
		return -2
	}
	i := int((y-l.Header)/l.Cell*l.Columns + x/(l.W/l.Columns))
	if i >= buttons {
		return -1
	}
	return i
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
