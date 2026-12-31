package main

// mark is one label drawn over the mirrored image. Ring is the movement stick outline.
type mark struct {
	X, Y, R int32
	Label   string
	Ring    bool
	Kind    int
}

// marks is comparable, so the overlay repaints only when something changed.
type marks struct {
	W, H, Size int32
	N          int
	Items      [slots]mark
}

func (v *marks) add(m mark) {
	v.Items[v.N] = m
	v.N++
}

// kindInk is the outline of a key: white for a plain touch, the others as in the key editor.
var kindInk = [kinds]int{0xffffff, 0xffb347, 0x5fe0b0, 0xc9a2ff, 0xff8fb8}
var radii = [6]int{4, 6, 8, 10, 12, 16}

// keyMarks uses the same letterbox and coord as the touch input,
// so a label sits exactly where its key presses.
func keyMarks(m Mapping, w, h int32) marks {
	v := marks{W: w, H: h, Size: max(12, min(26, min(w, h)*4/100))}
	for i := range m.Points {
		if i > 0 && i < 5 || i > 0 && m.Keys[i] == 0 {
			continue
		}
		x0, y0, nw, nh, ok := letterbox(w, h, m.Points[i].Aspect)
		if !ok {
			continue
		}
		x, y, ok := m.Points[i].coord(nw, nh)
		if !ok {
			continue
		}
		x += x0
		y += y0
		if i > 0 {
			v.add(mark{X: x, Y: y, R: v.Size, Label: names[m.Keys[i]], Kind: m.Kinds[i]})
			continue
		}
		r := min(nw, nh) * int32(radii[m.Radius]) / 100
		v.add(mark{X: x, Y: y, R: r, Ring: true})
		d := max(r, v.Size*9/5)
		for j, p := range []point32{{0, -d}, {-d, 0}, {0, d}, {d, 0}} {
			if m.Keys[j+1] != 0 {
				v.add(mark{X: x + p.X, Y: y + p.Y, R: v.Size * 3 / 4, Label: names[m.Keys[j+1]]})
			}
		}
	}
	return v
}

type point32 struct{ X, Y int32 }
