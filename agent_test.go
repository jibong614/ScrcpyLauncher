package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

const frontSample = `  Display: mDisplayId=0 (organized)
    init=1080x2340 420dpi cur=1080x2340 app=1080x2340
        InsetsSource id=3 type=ime frame=[0,1636][1080,2340] visibleFrame=[0,1636][1080,2340] visible=true flags= sideHint=BOTTOM
  mCurrentFocus=Window{ac84dff u0 com.a.mail/com.a.mail.Main}
  Display: mDisplayId=7 (organized)
    init=400x300 160dpi cur=400x300 app=400x300
  mCurrentFocus=Window{1111111 u0 com.other/.Main}
  Window #0 Window{fbe3e83 u0 NotificationShade}:
    mOwnerUid=10185 showForAllUsers=true package=com.android.systemui appop=NONE
  Window #1 Window{ac84dff u0 com.a.mail/com.a.mail.Main}:
    mOwnerUid=1000 showForAllUsers=false package=com.a.mail appop=NONE
  mWakefulness=Awake
      showing=false
`

func TestParseFront(t *testing.T) {
	f := parseFront(strings.ReplaceAll(frontSample, "\n", "\r\n"))
	if f != (phoneFront{"com.a.mail", point32{1080, 2340}, false, true, rect{0, 1636, 1080, 2340}}) {
		t.Fatalf("%+v", f)
	}
	// The app is still the focused one, but the panel over it has the input.
	if f = parseFront(strings.Replace(frontSample, "Focus=Window{ac84dff u0 com.a.mail/com.a.mail.Main}", "Focus=Window{fbe3e83 u0 NotificationShade}", 1)); f.App != "com.android.systemui" {
		t.Fatalf("%+v", f)
	}
	// A window that only calls itself like the app does not pass for it.
	if f = parseFront(strings.Replace(frontSample, "package=com.a.mail ", "package=com.evil ", 1)); f.App != "com.evil" {
		t.Fatalf("%+v", f)
	}
	f = parseFront(strings.NewReplacer("Focus=Window{ac84dff u0 com.a.mail/com.a.mail.Main}", "Focus=null", "showing=false", "showing=true", " visible=true", " visible=false", "Awake", "Asleep").Replace(frontSample))
	if f.App != "" || f.Keys != (rect{}) || !f.Locked || f.Awake {
		t.Fatalf("%+v", f)
	}
}

func n(class, attrs, bounds string, kids ...string) string {
	return `<node class="` + class + `" package="com.a.mail" enabled="true" ` + attrs + ` bounds="` + bounds + `">` + strings.Join(kids, "") + `</node>`
}
func TestParseScreen(t *testing.T) {
	s := `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?><hierarchy rotation="0">` + n("Frame", `clickable="true"`, "[0,0][1080,2340]",
		n("Text", `text="받은&#10;편지함"`, "[0,100][1080,200]"),
		n("Row", `clickable="true"`, "[0,200][1080,400]", n("Text", `text="알림"`, "[0,200][500,300]"), n("Text", `text="켜져 있음"`, "[0,300][500,400]"), n("Switch", `checkable="true" checked="true"`, "[900,200][1080,400]"), n("Button", `clickable="true" content-desc="더보기"`, "[600,200][800,400]")),
		n("android.widget.EditText", `focused="true" text="abc"`, "[0,500][1080,600]"),
		n("android.widget.EditText", `password="true" text="1234"`, "[0,600][1080,700]"),
		n("Image", `clickable="true" resource-id="com.a.mail:id/send_button"`, "[900,2200][1080,2340]"),
		n("List", `scrollable="true"`, "[0,700][1080,2200]", n("Text", `text="밖"`, "[0,2400][100,2500]"), n("Button", `clickable="true" text="끔"`, "[0,700][0,800]"))) + `</hierarchy>`
	size := point32{1080, 2340}
	v, e := parseScreen(s, size)
	if e != nil || v.App != "com.a.mail" || !v.Scroll {
		t.Fatal(e, v)
	}
	got := v.text("메일", agentView(size))
	for _, want := range []string{`[1] "받은 편지함" (295,82)` + "\n", `[2] "알림 / 켜져 있음" (295,164) · 누르기 · 켜짐`, `[3] "더보기" (383,164) · 누르기` + "\n", `[4] "abc" (295,301) · 입력 칸 · 커서 있음`, `[5] "비밀번호 칸"`, `[6] "send button"`, "591x1280"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%s\nmissing %s", got, want)
		}
	}
	v.cover(rect{0, 1636, 1080, 2340}, size)
	if !v.List[5].Covered || v.List[4].Covered || !strings.Contains(v.text("메일", agentView(size)), `[6] "send button" (542,1241) · 누르기 · 키보드에 가려짐`) {
		t.Fatal(v.text("메일", agentView(size)))
	}
	if len(v.List) != 6 || strings.Contains(got, "1234") {
		t.Fatal(got)
	}
	if e := under(v.List, point32{383, 164}); e == nil || e.Label != "더보기" {
		t.Fatal(e)
	}
	if e := under(v.List, point32{20, 160}); e == nil || e.Label != "알림 / 켜져 있음" {
		t.Fatal(e)
	}
	if under(v.List, point32{20, 1000}) != nil {
		t.Fatal("empty place")
	}
	for _, bad := range []string{"", "ERROR: could not get idle state.", "<hierarchy></hierarchy>", s[:900]} {
		if _, e := parseScreen(bad, size); e == nil {
			t.Fatal(bad)
		}
	}
	if v, e = parseScreen("<hierarchy>"+strings.Repeat(n("Text", `text="줄"`, "[0,0][10,10]"), elementLimit+5)+"</hierarchy>", size); e != nil || len(v.List) != elementLimit || v.More != 5 {
		t.Fatal(e, len(v.List), v.More)
	}
}
func TestAgentView(t *testing.T) {
	for _, s := range []point32{{1080, 2340}, {2340, 1080}, {720, 1280}, {1440, 3200}} {
		v := agentView(s)
		if max(v.X, v.Y) > agentSide {
			t.Fatal(v)
		}
		for _, p := range []point32{{0, 0}, {s.X - 1, s.Y - 1}, {s.X / 3, s.Y / 5}} {
			q := rescale(rescale(p, s, v), v, s)
			if max(q.X-p.X, p.X-q.X, q.Y-p.Y, p.Y-q.Y) > 2 || q.X >= s.X || q.Y >= s.Y {
				t.Fatal(s, p, q)
			}
		}
	}
}
func TestRisky(t *testing.T) {
	for _, s := range []string{"결제하기", "12,000원 결제", "송금", "메시지 전송", "보내기", "삭제", "회원 탈퇴", "바로 구매", "Send", "send button", "Buy now", "Place order", "지금 충전하기"} {
		if !risky(s) {
			t.Error("asks not:", s)
		}
	}
	for _, s := range []string{"", "확인", "출석체크하고 포인트 받기", "결제 내역", "주문 조회", "송금 한도", "삭제된 항목", "충전 중", "Sender", "Payment history", strings.Repeat("긴 기사 ", 20) + "결제"} {
		if risky(s) {
			t.Error("asks:", s)
		}
	}
}
func TestAllowed(t *testing.T) {
	c := baseConfig()
	if c.AI || c.allowed("") != nil || c.allowed("com.a.mail") != nil {
		t.Fatal("closed at first")
	}
	c.AIApps = []game{{"com.a.mail", "Mail"}}
	if !c.valid() || c.allowed("mail") == nil || c.allowed("com.a.mail") == nil || c.allowed("com.a.mail2") != nil || c.allowed("") != nil {
		t.Fatal("allowed")
	}
	if c.AIApps[0].ID = "com.a; reboot"; c.valid() {
		t.Fatal("shell characters")
	}
}
func TestAgentBytes(t *testing.T) {
	if b := appendPaste(nil, "한a"); !bytes.Equal(b, append([]byte{9, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 4}, "한a"...)) {
		t.Fatal(b)
	}
	b := appendErase(nil, 3)
	if len(b) != 12*14 || !bytes.Equal(b[:14], []byte{0, 0, 0, 0, 0, 29, 0, 0, 0, 0, 0, 0, 16, 0}) || b[28+5] != 67 {
		t.Fatal(b)
	}
}
func TestSwipePath(t *testing.T) {
	v := point32{600, 1200}
	if a, b, e := swipePath(agentArgs{Direction: "down"}, v); e != nil || a.Y <= b.Y || a.X != b.X {
		t.Fatal(a, b, e)
	}
	if _, _, e := swipePath(agentArgs{}, v); e == nil {
		t.Fatal("no places")
	}
	x, y, far := int32(5), int32(6), int32(9999)
	if _, b, e := swipePath(agentArgs{X: &x, Y: &y, ToX: &far, ToY: &y}, v); e != nil || b != (point32{599, 6}) {
		t.Fatal(b, e)
	}
}

// talk runs the server on the given lines and returns the answers by id.
func talk(t *testing.T, do func(context.Context, agentCall) agentReply, lines ...string) map[string]map[string]any {
	in, feed := io.Pipe()
	var out bytes.Buffer
	done := make(chan struct{})
	go func() { mcpServe(in, &out, do); close(done) }()
	for _, l := range lines {
		io.WriteString(feed, l+"\n")
	}
	time.Sleep(80 * time.Millisecond)
	feed.Close()
	<-done
	all := map[string]map[string]any{}
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(l), &m) != nil || m["jsonrpc"] != "2.0" {
			t.Fatal(l)
		}
		id, _ := json.Marshal(m["id"])
		all[string(id)] = m
	}
	return all
}
func TestMCP(t *testing.T) {
	stopped := make(chan bool, 1)
	do := func(ctx context.Context, c agentCall) agentReply {
		if c.Name == "wait" {
			select {
			case <-ctx.Done():
				stopped <- true
			case <-time.After(3 * time.Second):
				stopped <- false
			}
		}
		return agentText(c.Name+string(c.Args), false)
	}
	a := talk(t, do,
		`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":"a","method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"wait","arguments":{"seconds":9}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"tap","arguments":{"element":1}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"reboot"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":6,"method":"ping"}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":2}}`,
		`{"jsonrpc":"2.0","id":7,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"initialize","params":{"protocolVersion":"2099-01-01"}}`,
		`not json`)
	get := func(id, part string) map[string]any { m, _ := a[id][part].(map[string]any); return m }
	if get("0", "result")["protocolVersion"] != "2025-06-18" || get("9", "result")["protocolVersion"] != mcpOld[0] {
		t.Fatal(a["0"], a["9"])
	}
	if l, _ := get(`"a"`, "result")["tools"].([]any); len(l) != len(mcpTools()) {
		t.Fatal(a[`"a"`])
	}
	if a["2"] != nil || !<-stopped {
		t.Fatal("cancelled call", a["2"])
	}
	if s, _ := json.Marshal(get("3", "result")); !strings.Contains(string(s), `"isError":false`) || !strings.Contains(string(s), `tap{\"element\":1}`) || !strings.Contains(string(s), `"resultType":"complete"`) {
		t.Fatal(string(s))
	}
	for id, code := range map[string]float64{"4": -32602, "5": -32601, "8": -32022, "null": -32700} {
		if get(id, "error")["code"] != code {
			t.Fatal(id, a[id])
		}
	}
	if a["6"]["result"] == nil || get("7", "result")["resultType"] != "complete" {
		t.Fatal(a["6"], a["7"])
	}
}
