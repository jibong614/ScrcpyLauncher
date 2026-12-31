package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const pkg = "com.netmarble.arthdal"

func TestParseApps(t *testing.T) {
	long := "아주 긴 이름을 가진 게임이라서 서른 글자를 넘는 경우입니다 정말로"
	out := "[server] INFO: List of apps:\r\n" + fmt.Sprintf(" * %-30s %s\r\n", "설정", "com.android.settings") +
		fmt.Sprintf(" - %-30s %s\r\n", "아스달 연대기", pkg) + " - " + long + "\r\n   " + strings.Repeat(" ", 30) + " com.a.long_name\r\n" +
		fmt.Sprintf(" - %-30s %s\n", "Bad", "com.x;reboot") + fmt.Sprintf(" - %-30s %s\n", "My Game 2", "com.b.game")
	want := []game{{pkg, "아스달 연대기"}, {"com.a.long_name", long}, {"com.b.game", "My Game 2"}}
	if got := parseApps(out, true); len(got) != 4 || got[0] != (game{"com.android.settings", "설정"}) {
		t.Fatalf("%q", got)
	}
	if got := parseApps(out, false); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
}
func TestOnlyGames(t *testing.T) {
	apps := []game{{"com.a.game", "A"}, {"com.b.mail", "B"}}
	if s := modesCommand(apps); s != "for p in com.a.game com.b.mail; do cmd game list-modes $p; done" {
		t.Fatal(s)
	}
	list, ok := onlyGames(apps, "com.a.game current mode: standard, available game modes: [standard,custom]\ncom.b.mail current mode: unsupported, available game modes: []\n")
	if !ok || len(list) != 1 || list[0].Name != "A" {
		t.Fatal(list, ok)
	}
	if list, ok = onlyGames(apps, "Unknown command: list-modes\n"); ok || len(list) != 2 {
		t.Fatal(list, ok)
	}
}
func TestScale(t *testing.T) {
	s := "[Name:com.a.game Modes: {2=[Game Mode:2,Scaling:0.7,Use Angle:false,Fps:0], 3=[Game Mode:3,Scaling:0.5,Fps:0]}]"
	if !scaleResult(s, 70) || scaleResult(s, 50) || scaleResult(s, 80) || !scaleResult("Scaling: 0.8", 80) || scaleResult("Scaling: 0.85", 80) {
		t.Fatal("scaling")
	}
	if scaleResult("No intervention found", 80) || scaleResult("not supported scaling: 0.8", 80) {
		t.Fatal("refused")
	}
	c := baseConfig()
	for _, n := range []int{50, 60, 70, 80, 90} {
		if c.Scale = n; !c.valid() || scaleArg(n) != fmt.Sprint(float64(n)/100) {
			t.Fatal(n)
		}
	}
	for _, n := range []int{0, 40, 55, 100} {
		if c.Scale = n; c.valid() {
			t.Fatal("accepted", n)
		}
	}
	c = baseConfig()
	if c.App != "" || !c.valid() {
		t.Fatal("no game should be chosen at first")
	}
	if c.App = pkg; !c.valid() {
		t.Fatal("chosen game")
	}
	if c.App = "com.a;reboot"; c.valid() {
		t.Fatal("package")
	}
}
