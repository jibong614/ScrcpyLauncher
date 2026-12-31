package main

import (
	"bufio"
	"strings"
	"testing"
)

func TestFrontApp(t *testing.T) {
	main := "  Display: mDisplayId=0 (organized)\n  mFocusedApp=ActivityRecord{239184037 u0 com.game.a/.Main t16}\n"
	other := "  Display: mDisplayId=7 (organized)\n  mFocusedApp=ActivityRecord{1 u0 com.other/.Main t2}\n"
	for s, want := range map[string]string{
		main:         "com.game.a",
		other + main: "com.game.a",
		main + other: "com.game.a",
		"  Display: mDisplayId=0\n  mFocusedApp=null\n" + other:                                                  "",
		"  mFocusedApp=AppWindowToken{8f1 token=Token{3a ActivityRecord{77 u10 com.game.b/com.game.b.Main t5}}}": "com.game.b",
		"": "",
	} {
		if got := frontApp(s); got != want {
			t.Errorf("%q: %q", s, got)
		}
	}
	r := bufio.NewScanner(strings.NewReader("one" + frontEnd + "\n" + frontEnd + "\ncut"))
	r.Split(frontScan)
	var all []string
	for r.Scan() {
		all = append(all, r.Text())
	}
	if len(all) != 2 || all[0] != "one" || all[1] != "\n" {
		t.Fatalf("%q", all)
	}
}
func TestFollower(t *testing.T) {
	c := Config{Layouts: []Layout{{Name: "0"}, {Name: "1", App: "a.a"}, {Name: "2", App: "b.b"}}}
	if !hasApps(c) || hasApps(Config{Layouts: c.Layouts[:1]}) {
		t.Fatal("hasApps")
	}
	var f follower
	for n, v := range []struct {
		app       string
		use, want int // use is the layout at that moment
	}{{"", 0, -1}, {"home", 0, -1}, {"a.a", 0, 1}, {"a.a", 1, -1},
		{"a.a", 2, -1},  // changed with F8
		{"home", 2, -1}, //
		{"a.a", 2, -1},  // back in the same game: the choice stays
		{"b.b", 2, -1},  // already right
		{"a.a", 2, 1}} {
		c.Layout = v.use
		if got := f.next(c, v.app); got != v.want {
			t.Fatal(n, got)
		}
	}
	for range awayLimit {
		if f.next(c, "home") != -1 {
			t.Fatal("home")
		}
	}
	c.Layout = 0
	if f.next(c, "a.a") != 1 {
		t.Fatal("back after a while")
	}
}
