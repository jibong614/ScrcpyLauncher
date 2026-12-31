package main

import (
	"math"
	"regexp"
	"strconv"
)

type Spot struct{ X, Y, Aspect float64 }

// Step is a further place of a macro, on the same screen as the spot of its slot.
type Step struct {
	X, Y float64
	Wait int // ms after the place before it
}

const maxSteps, maxWait = 9, 10000

// slots: 0 is the movement stick, 1-4 its keys, the rest are touches.
const slots = 21

type Mapping struct {
	On     bool
	Points [slots]Spot
	Keys   [slots]int
	Kinds  [slots]int // kindTap … kindLook
	Args   [slots]int // see argLimits
	Steps  [slots][]Step
	Tapes  [slots]*Tape // a macro with a tape plays it instead of its steps
	Radius int
}

var names = []string{"미지정", "Space", "Enter", "Tab", "↑", "←", "↓", "→"}
var codes = []int{0, 32, 13, 9, 38, 37, 40, 39}

func init() {
	for _, c := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789" {
		names = append(names, string(c))
		codes = append(codes, int(c))
	}
	// Saved layouts store positions in this list, so new keys go to the end.
	names = append(names, "좌클릭", "우클릭", "휠클릭")
	codes = append(codes, 1, 2, 4)
}
func defaults() Mapping {
	m := Mapping{On: true, Radius: 2}
	for i, c := range " WASDQERF1234" {
		for j, v := range codes {
			if int(c) == v {
				m.Keys[i] = j
			}
		}
	}
	return m
}

// Letterbox correction and coord share this limit, so no ratio falls between them.
func offAspect(w, h int32, aspect float64) bool {
	return math.Abs(float64(w)/float64(h)/aspect-1) > .025
}

// letterbox returns the part of a w×h window that shows an image of the given aspect.
// It fails when the spot is not placed or belongs to the other screen orientation.
func letterbox(w, h int32, aspect float64) (int32, int32, int32, int32, bool) {
	if w < 2 || h < 2 || aspect <= 0 {
		return 0, 0, 0, 0, false
	}
	if !offAspect(w, h, aspect) {
		return 0, 0, w, h, true
	}
	if (w > h) != (aspect > 1) {
		return 0, 0, 0, 0, false
	}
	if float64(w)/float64(h) > aspect {
		n := int32(math.Round(float64(h) * aspect))
		return (w - n) / 2, 0, n, h, true
	}
	n := int32(math.Round(float64(w) / aspect))
	return 0, (h - n) / 2, w, n, true
}
func (p Spot) coord(w, h int32) (int32, int32, bool) {
	if w < 2 || h < 2 || p.Aspect <= 0 || offAspect(w, h, p.Aspect) || p.X < 0 || p.Y < 0 || p.X > 1 || p.Y > 1 {
		return 0, 0, false
	}
	return int32(math.Round(p.X * float64(w-1))), int32(math.Round(p.Y * float64(h-1))), true
}
func vector(d [slots]bool, r float64) (int32, int32, bool) {
	x, y := 0., 0.
	if d[1] {
		y--
	}
	if d[2] {
		x--
	}
	if d[3] {
		y++
	}
	if d[4] {
		x++
	}
	n := math.Hypot(x, y)
	if n == 0 {
		return 0, 0, false
	}
	return int32(math.Round(x * r / n)), int32(math.Round(y * r / n)), true
}

var fpsPattern = regexp.MustCompile(`(?m)([0-9]+) fps(?: \(\+([0-9]+) frames skipped\))?`)

func fpsLine(b []byte) string {
	hits := fpsPattern.FindAllSubmatch(b, -1)
	if len(hits) == 0 {
		return ""
	}
	h := hits[len(hits)-1]
	n, _ := strconv.Atoi(string(h[2]))
	return "미러링   " + string(h[1]) + " FPS     건너뜀 " + strconv.Itoa(n) + " 프레임"
}
