package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLayoutFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "배치.json")
	m := defaults()
	m.Points[slots-1] = Spot{.25, .75, 2}
	m.Keys[slots-1] = 9
	m.Kinds[slots-1] = kindMacro
	m.Steps[slots-1] = []Step{{.5, .25, 300}, {0, 1, 0}}
	want := []Layout{{Name: "게임", Map: m, App: "com.example.game", AppName: "게임"}}
	out := []Layout{want[0]}
	out[0].Shot = "0123456789abcdef"
	if e := writeLayouts(p, out); e != nil || out[0].Shot == "" {
		t.Fatal(e)
	}
	if got, e := readLayouts(p); e != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, e)
	}
	for _, s := range []string{"", "{}", `{"App":"ScrcpyLauncher","Layouts":[]}`, `{"App":"x","Layouts":[{"Name":"a"}]}`,
		`{"App":"ScrcpyLauncher","Layouts":[{"Name":"a","Map":{"Keys":[9999]}}]}`,
		`{"App":"ScrcpyLauncher","Layouts":[{"Name":"a","Map":{"Points":[{"X":5,"Y":0,"Aspect":1}]}}]}`,
		`{"App":"ScrcpyLauncher","Layouts":[{"Name":"a","App":"x; reboot"}]}`,
		`{"App":"ScrcpyLauncher","Layouts":[{"Name":"a","Map":{"Steps":[[{"X":2}]]}}]}`,
		`{"App":"ScrcpyLauncher","Layouts":[{"Name":"a","Map":{"Steps":[[{"Wait":99999}]]}}]}`,
		`{"App":"ScrcpyLauncher","Layouts":[{"Name":"a","Map":{"Steps":[[{},{},{},{},{},{},{},{},{},{}]]}}]}`} {
		os.WriteFile(p, []byte(s), 0600)
		if _, e := readLayouts(p); e == nil {
			t.Fatal("accepted", s)
		}
	}
	if s := fileName(`a/b:c. `); s != "키 배치 - a_b_c.json" {
		t.Fatal(s)
	}
}
func TestNextLayout(t *testing.T) {
	c := Config{}
	if nextLayout(c) != -1 {
		t.Fatal("none")
	}
	c.Layouts = make([]Layout, 3)
	for _, want := range []int{1, 2, 0} {
		if c.Layout = nextLayout(c); c.Layout != want {
			t.Fatal(c.Layout, want)
		}
	}
}

// Settings from 1.1.0 and older hold 13 slots; the added ones must start empty.
func TestOldSlots(t *testing.T) {
	d := t.TempDir()
	b, _ := json.Marshal(baseConfig())
	var raw map[string]any
	json.Unmarshal(b, &raw)
	m := raw["Map"].(map[string]any)
	m["Points"] = m["Points"].([]any)[:13]
	m["Keys"] = m["Keys"].([]any)[:13]
	raw["Layouts"] = []any{map[string]any{"Name": "기본", "Map": m}}
	b, _ = json.Marshal(raw)
	os.WriteFile(filepath.Join(d, "flip6.json"), b, 0600)
	c := load(d)
	if len(c.Layouts) != 1 || !reflect.DeepEqual(c.Map, defaults()) || !reflect.DeepEqual(c.Layouts[0].Map, defaults()) {
		t.Fatal(c)
	}
}
