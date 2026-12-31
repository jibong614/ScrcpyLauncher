package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	c := baseConfig()
	c.Map.On = true
	a, e := c.args(false)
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
	d := t.TempDir()
	c.Serial = "test"
	c.Layouts = []Layout{{"기본", c.Map}, {"게임 2", defaults()}}
	c.Layout = 1
	b, _ := json.Marshal(c)
	os.WriteFile(filepath.Join(d, "flip5.json"), b, 0600)
	if !reflect.DeepEqual(load(d), c) {
		t.Fatal("save")
	}
	if a, _ = c.args(true); !strings.Contains(strings.Join(a, " "), "--mouse=disabled") || !c.separate() {
		t.Fatal("hands")
	}
	c.Serial = ""
	c.View = true
	if c.separate() {
		t.Fatal("view only")
	}
	a, _ = c.args(false)
	if strings.Contains(strings.Join(a, " "), "--mouse") {
		t.Fatal("view")
	}
}
func TestLayouts(t *testing.T) {
	c := baseConfig()
	if !c.valid() {
		t.Fatal("no layouts")
	}
	c.Layout = 1
	if c.valid() {
		t.Fatal("index without layouts")
	}
	c.Layouts = []Layout{{"a", defaults()}, {"b", defaults()}}
	if !c.valid() {
		t.Fatal("two layouts")
	}
	c.Layouts[0].Map.Keys[5] = len(names)
	if c.valid() {
		t.Fatal("key out of range")
	}
	c.Layouts[0] = Layout{strings.Repeat("가", 41), defaults()}
	if c.valid() {
		t.Fatal("long name")
	}
}
