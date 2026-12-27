package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	c := baseConfig()
	c.Map.On = true
	a, e := c.args()
	if e != nil {
		t.Fatal(e)
	}
	for _, k := range []string{"--hwdec=d3d11va", "--video-buffer=30", "--keyboard=disabled", "--mouse=sdk", "--max-size=1920", "--video-bit-rate=16M", "--stay-awake", "--keep-active"} {
		if !strings.Contains(strings.Join(a, " "), k) {
			t.Fatal(k)
		}
	}
	for i := 0; i < 7; i++ {
		if pinch(10, 1, i) != pinch(10, -1, 6-i) {
			t.Fatal(i)
		}
	}
	if scaleResult("No intervention found") || scaleResult("not supported scaling: 0.8") || !scaleResult("Scaling: 0.8") {
		t.Fatal("scale status")
	}
	d := t.TempDir()
	c.Serial = "test"
	b, _ := json.Marshal(c)
	os.WriteFile(filepath.Join(d, "flip5.json"), b, 0600)
	if load(d) != c {
		t.Fatal("save")
	}
	c.Serial = ""
	c.View = true
	a, _ = c.args()
	if strings.Contains(strings.Join(a, " "), "--mouse") {
		t.Fatal("view")
	}
}
