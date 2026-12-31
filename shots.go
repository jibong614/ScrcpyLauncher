package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The picture behind a layout is kept on this PC, so keys can be moved without the phone.
var shotRE = regexp.MustCompile(`^[0-9a-f]{16}$`)

func shotPath(dir, name string) string { return filepath.Join(dir, "screens", name+".jpg") }

// toJPEG makes a screenshot of the phone about ten times smaller.
func toJPEG(b []byte) ([]byte, error) {
	im, e := png.Decode(bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	var out bytes.Buffer
	e = jpeg.Encode(&out, im, &jpeg.Options{Quality: 88})
	return out.Bytes(), e
}

// keepShot returns the name for Layout.Shot.
func keepShot(dir string, b []byte) (string, error) {
	name := fmt.Sprintf("%x", sha256.Sum256(b))[:16]
	p := shotPath(dir, name)
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return "", e
	}
	return name, os.WriteFile(p, b, 0600)
}
func readShot(dir, name string) []byte {
	if !shotRE.MatchString(name) {
		return nil
	}
	b, _ := os.ReadFile(shotPath(dir, name))
	return b
}
func (c Config) shots() (list []string) {
	for _, l := range c.Layouts {
		if l.Shot != "" {
			list = append(list, l.Shot)
		}
	}
	return
}

// dropShots deletes the pictures that no layout uses any more. extra was just taken and is not saved yet.
func dropShots(dir string, c Config, extra string) {
	keep := append(c.shots(), extra)
	files, _ := os.ReadDir(filepath.Join(dir, "screens"))
	for _, f := range files {
		name, ok := strings.CutSuffix(f.Name(), ".jpg")
		if ok && shotRE.MatchString(name) && !slices.Contains(keep, name) {
			os.Remove(shotPath(dir, name))
		}
	}
}
