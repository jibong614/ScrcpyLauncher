package main

import (
	"syscall"
	"unsafe"
)

func font(px int32) uintptr {
	return call(gd, "CreateFontW", uintptr(-px), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Malgun Gothic"))))
}
func rgb(c int) uintptr { return uintptr((c&255)<<16 | (c & 65280) | c>>16) }
func fill(d uintptr, r rect, col int) {
	b := call(gd, "CreateSolidBrush", rgb(col))
	call(u, "FillRect", d, uintptr(unsafe.Pointer(&r)), b)
	call(gd, "DeleteObject", b)
}
func textOn(d uintptr, r rect, s string, f uintptr, col int) {
	call(gd, "SelectObject", d, f)
	call(gd, "SetTextColor", d, rgb(col))
	call(u, "DrawTextW", d, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x8825)
}
func paint(h, dc uintptr) {
	bounds := getRect(h)
	w, b := bounds.R-bounds.L, bounds.B-bounds.T
	if w < 2 || b < 2 {
		return
	}
	d := call(gd, "CreateCompatibleDC", dc)
	bmp := call(gd, "CreateCompatibleBitmap", dc, uintptr(w), uintptr(b))
	old := call(gd, "SelectObject", d, bmp)
	call(gd, "SetBkMode", d, 1)
	fill(d, rect{0, 0, w, b}, 0x111c31)
	if h == veil {
		// nothing to draw
	} else if h == signWin {
		fill(d, rect{0, 0, w, b}, 0xb3303b)
		textOn(d, rect{10, 0, w - 10, b}, signText, signFont, 0xffffff)
	} else if h == keysWin {
		paintKeys(d)
	} else if h == tip {
		textOn(d, rect{5, 0, w - 5, b}, caption, normal, 0xf4f7ff)
	} else if geom.Columns > 0 {
		if !folded {
			if snap.metrics {
				t := geom.Header / 6
				v := snap.h
				color := 0x63e4bd
				if v.level != "0" && v.level != "—" {
					color = 0xffb25c
				}
				for j, l := range []string{v.route, snap.fps + " fps", v.battery, "B " + v.batTemp, "AP " + v.ap, "T " + v.level} {
					y := int32(j) * t
					ink := 0xcedaf1
					if j == 1 {
						ink = 0x7fc5ff
					}
					if j == 2 || j == 5 {
						ink = color
					}
					textOn(d, rect{0, y, w, y + t}, l, small, ink)
				}
			} else {
				textOn(d, rect{0, 0, w, geom.Header}, snap.fps+" fps", small, 0x82c7ff)
			}
		}
		width := geom.W / geom.Columns
		for at, i := range cells {
			x, y := geom.place(int32(at))
			on := (i == 11 && snap.mapping || i == 12 && snap.wheel) && !snap.paused && !snap.view || i == 16 && snap.paused || i == 9 && snap.off || i == 17 && snap.overlay && !snap.view || i == btnRecord && snap.recording || i == btnDemo && snap.demo != demoOff
			ink := 0xdce7fa
			bg := 0x111c31
			if on {
				bg = 0x2159c7
				ink = 0xffffff
			}
			if i == btnRecord {
				ink = 0xff8f87
			}
			live := on && (i == btnRecord || i == btnDemo && snap.demo == demoOn)
			if live {
				bg, ink = 0xb3303b, 0xffffff
			}
			if i == 0 {
				ink = 0x83bcff
			}
			if i == 8 {
				ink = 0xffa595
			}
			if snap.view && i != 0 && i != 13 && i != 14 && i != 15 && i != btnRecord {
				ink = 0x657692
			}
			if hot == i {
				if live {
					bg = 0xcf4450
				} else if on {
					bg = 0x3977ef
				} else {
					bg = 0x334765
				}
			}
			if on || hot == i {
				fill(d, rect{x + 3, y + 1, x + width - 3, y + geom.Cell - 1}, bg)
			}
			if geom.Columns == 1 && (at == 0 || int32(at) == geom.Top || int32(at) < geom.Top && barGroup[i] != barGroup[cells[at-1]]) {
				fill(d, rect{x + 6, y, x + width - 6, y + 1}, 0x314460)
			}
			icon(d, x+width/2, y+geom.Cell/2, min(width, geom.Cell)*62/100, i, ink)
			if folded {
				break
			}
		}
	}
	call(gd, "BitBlt", dc, 0, 0, uintptr(w), uintptr(b), d, 0, 0, 0xcc0020)
	call(gd, "SelectObject", d, old)
	call(gd, "DeleteObject", bmp)
	call(gd, "DeleteDC", d)
}
func icon(d uintptr, cx, cy, size int32, i, color int) {
	pen := call(gd, "CreatePen", 0, uintptr(max(2, size/11)), rgb(color))
	op := call(gd, "SelectObject", d, pen)
	ob := call(gd, "SelectObject", d, call(gd, "GetStockObject", 5))
	defer func() {
		call(gd, "SelectObject", d, op)
		call(gd, "SelectObject", d, ob)
		call(gd, "DeleteObject", pen)
	}()
	x := func(v int) uintptr { return uintptr(cx + (int32(v)-12)*size/24) }
	y := func(v int) uintptr { return uintptr(cy + (int32(v)-12)*size/24) }
	line := func(v ...int) {
		call(gd, "MoveToEx", d, x(v[0]), y(v[1]), 0)
		for k := 2; k < len(v); k += 2 {
			call(gd, "LineTo", d, x(v[k]), y(v[k+1]))
		}
	}
	box := func(a, b, c, e int) { call(gd, "RoundRect", d, x(a), y(b), x(c), y(e), 4, 4) }
	circle := func(a, b, c, e int) { call(gd, "Ellipse", d, x(a), y(b), x(c), y(e)) }
	switch i {
	case 0:
		if folded {
			line(6, 5, 13, 12, 6, 19)
			line(13, 5, 20, 12, 13, 19)
		} else {
			line(11, 5, 4, 12, 11, 19)
			line(18, 5, 11, 12, 18, 19)
		}
	case 1:
		line(16, 4, 7, 12, 16, 20)
	case 2:
		line(2, 11, 12, 3, 22, 11)
		line(5, 10, 5, 20, 19, 20, 19, 10)
		line(10, 20, 10, 14, 14, 14, 14, 20)
	case 3:
		box(3, 7, 17, 21)
		line(7, 3, 21, 3, 21, 17)
	case 4:
		for _, v := range []int{5, 12, 19} {
			line(3, v, 21, v)
		}
	case 5, 6, 7:
		line(2, 9, 6, 9, 12, 4, 12, 20, 6, 15, 2, 15, 2, 9)
		if i == 7 {
			line(16, 9, 22, 15)
			line(16, 15, 22, 9)
		} else {
			line(15, 12, 23, 12)
			if i == 5 {
				line(19, 8, 19, 16)
			}
		}
	case 8:
		line(12, 2, 12, 11)
		line(7, 5, 4, 8, 3, 13, 5, 18, 9, 21, 15, 21, 19, 18, 21, 13, 20, 8, 17, 5)
	case 9:
		box(6, 2, 18, 22)
		line(10, 18, 14, 18)
		if snap.off {
			line(2, 3, 22, 21)
		}
	case 10:
		line(4, 12, 4, 7, 8, 3, 16, 3, 20, 7)
		line(14, 7, 20, 7, 20, 1)
		line(20, 12, 20, 17, 16, 21, 8, 21, 4, 17)
		line(4, 23, 4, 17, 10, 17)
	case 11:
		box(1, 5, 23, 19)
		for _, v := range []int{5, 10, 15, 19} {
			line(v, 9, v+1, 9)
			line(v, 12, v+1, 12)
		}
		line(8, 16, 16, 16)
	case 12:
		circle(3, 3, 17, 17)
		line(15, 15, 22, 22)
		line(6, 10, 14, 10)
		line(10, 6, 10, 14)
	case 13:
		line(2, 7, 7, 7, 9, 4, 15, 4, 17, 7, 22, 7, 22, 20, 2, 20, 2, 7)
		circle(8, 9, 16, 17)
	case 14:
		line(2, 9, 2, 3, 9, 3)
		line(15, 3, 22, 3, 22, 9)
		line(2, 15, 2, 21, 9, 21)
		line(15, 21, 22, 21, 22, 15)
	case 15:
		for j, v := range []int{5, 12, 19} {
			a := 7
			if j == 1 {
				a = 17
			}
			line(2, v, a-3, v)
			circle(a-3, v-3, a+3, v+3)
			line(a+3, v, 22, v)
		}
	case 16:
		if snap.paused {
			line(7, 4, 19, 12, 7, 20, 7, 4)
		} else {
			line(8, 4, 8, 20)
			line(16, 4, 16, 20)
		}
	case 17:
		line(2, 12, 7, 7, 12, 5, 17, 7, 22, 12, 17, 17, 12, 19, 7, 17, 2, 12)
		circle(9, 9, 15, 15)
		if !snap.overlay {
			line(4, 21, 20, 3)
		}
	case btnDemo:
		// The places of a macro and a dot for recording.
		line(5, 18, 10, 9, 15, 15)
		b := call(gd, "CreateSolidBrush", rgb(color))
		call(gd, "SelectObject", d, b)
		circle(2, 16, 8, 22)
		circle(7, 6, 13, 12)
		circle(14, 13, 22, 21)
		call(gd, "SelectObject", d, call(gd, "GetStockObject", 5))
		call(gd, "DeleteObject", b)
	case btnRecord:
		circle(2, 2, 22, 22)
		b := call(gd, "CreateSolidBrush", rgb(color))
		call(gd, "SelectObject", d, b)
		if snap.recording {
			box(8, 8, 17, 17)
		} else {
			circle(7, 7, 17, 17)
		}
		call(gd, "SelectObject", d, call(gd, "GetStockObject", 5))
		call(gd, "DeleteObject", b)
	}
}
