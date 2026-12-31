package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestShots(t *testing.T) {
	d := t.TempDir()
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 234, 108)))
	pic, e := toJPEG(b.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	if v, _, e := image.DecodeConfig(bytes.NewReader(pic)); e != nil || v.Width != 234 || v.Height != 108 {
		t.Fatal(v, e)
	}
	if _, e := toJPEG([]byte("\x89PNG broken")); e == nil {
		t.Fatal("broken")
	}
	a, _ := keepShot(d, pic)
	x, _ := keepShot(d, []byte("x"))
	n, _ := keepShot(d, []byte("new"))
	if !shotRE.MatchString(a) || !bytes.Equal(readShot(d, a), pic) || readShot(d, "../flip6") != nil {
		t.Fatal(a)
	}
	other := filepath.Join(d, "screens", "mine.jpg")
	os.WriteFile(other, nil, 0600)
	dropShots(d, Config{Layouts: []Layout{{Shot: a}, {}}}, n)
	if readShot(d, a) == nil || readShot(d, n) == nil || readShot(d, x) != nil {
		t.Fatal("wrong picture dropped")
	}
	if _, e := os.Stat(other); e != nil {
		t.Fatal("not our file")
	}
	dropShots(d, Config{}, "")
	if readShot(d, a) != nil {
		t.Fatal("kept")
	}
}
