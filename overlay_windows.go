package main

import "unsafe"

// The overlay is a layered, click-through window: keyColor becomes fully transparent
// and everything else is blended with the opacity from the settings.
const keyColor = 0x010203

var keysWin, keyFont, keyFontSmall uintptr
var keysShown bool
var keysPos point
var keysNow marks
var keysClear = -1

// setClear applies the transparency in percent.
func setClear(percent int) {
	if percent != keysClear {
		keysClear = percent
		call(u, "SetLayeredWindowAttributes", keysWin, rgb(keyColor), uintptr(255*(100-percent)/100), 3)
	}
}

func hideKeys() {
	if keysShown {
		call(u, "ShowWindow", keysWin, 0)
		keysShown = false
	}
}

// showKeys follows the client area of h. It reports true when the window was raised,
// in which case the toolbar has to be raised above it again.
func showKeys(h uintptr, m Mapping) bool {
	var box rect
	var base point
	if call(u, "GetClientRect", h, uintptr(unsafe.Pointer(&box))) == 0 || call(u, "ClientToScreen", h, uintptr(unsafe.Pointer(&base))) == 0 || box.R < 16 || box.B < 16 {
		hideKeys()
		return false
	}
	v := keyMarks(m, box.R, box.B)
	if v.N == 0 {
		hideKeys()
		return false
	}
	if v.Size != keysNow.Size {
		call(gd, "DeleteObject", keyFont)
		call(gd, "DeleteObject", keyFontSmall)
		keyFont = font(v.Size)
		keyFontSmall = font(v.Size * 6 / 10)
	}
	raised := !keysShown || base != keysPos || v.W != keysNow.W || v.H != keysNow.H
	changed := raised || v != keysNow
	keysNow = v
	keysPos = base
	if raised {
		show(keysWin, base.X, base.Y, v.W, v.H)
		keysShown = true
	}
	if changed {
		invalidate(keysWin)
	}
	return raised
}

func paintKeys(d uintptr) {
	fill(d, rect{0, 0, keysNow.W, keysNow.H}, keyColor)
	body := call(gd, "CreateSolidBrush", rgb(0x173a86))
	pen := call(gd, "CreatePen", 0, 2, rgb(0xffffff))
	oldBrush := call(gd, "SelectObject", d, body)
	oldPen := call(gd, "SelectObject", d, pen)
	hollow := call(gd, "GetStockObject", 5)
	for _, m := range keysNow.Items[:keysNow.N] {
		if m.Ring {
			call(gd, "SelectObject", d, hollow)
		} else {
			call(gd, "SelectObject", d, body)
		}
		r := rect{m.X - m.R, m.Y - m.R, m.X + m.R, m.Y + m.R}
		call(gd, "Ellipse", d, uintptr(r.L), uintptr(r.T), uintptr(r.R), uintptr(r.B))
		if m.Label != "" {
			f := keyFont
			if len([]rune(m.Label)) > 2 {
				f = keyFontSmall
			}
			textOn(d, r, m.Label, f, 0xffffff)
		}
	}
	call(gd, "SelectObject", d, oldBrush)
	call(gd, "SelectObject", d, oldPen)
	call(gd, "DeleteObject", body)
	call(gd, "DeleteObject", pen)
}
