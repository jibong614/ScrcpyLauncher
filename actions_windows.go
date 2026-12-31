package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var launcher uintptr
var session int
var screenOff bool
var lastFPS time.Time
var battery health

type request struct {
	session, button int
	c               Config
}

var requests = make(chan request, 8)
var notices = make(chan string, 12)

func note(text string) {
	select {
	case notices <- text:
	default:
	}
	mu.Lock()
	state.Note = text
	state.Rev++
	mu.Unlock()
}
func statsLoop() {
	prev := -1
	var next time.Time
	for {
		select {
		case <-finished:
			return
		case <-time.After(time.Second):
		}
		mu.Lock()
		id, c, yes := session, current, run != nil && cfg.Toolbar && cfg.Monitor
		if run != nil && !lastFPS.IsZero() && time.Since(lastFPS) > 4*time.Second {
			state.Fps = ""
		}
		if !yes || prev != id {
			battery = health{}
			state.Info = ""
		}
		mu.Unlock()
		if !yes {
			prev = -1
			continue
		}
		if id == prev && time.Now().Before(next) {
			continue
		}
		prev = id
		next = time.Now().Add(12 * time.Second)
		s, e := adb(c, "shell", "dumpsys battery; dumpsys thermalservice")
		if e != nil {
			s = ""
		}
		v := parseHealth(s, c.Serial)
		mu.Lock()
		if run != nil && id == session {
			battery = v
			state.Info = v.label()
		}
		mu.Unlock()
	}
}
func shotFolder() string {
	if home, e := os.UserHomeDir(); e == nil {
		return filepath.Join(home, "Pictures", "Flip")
	}
	return filepath.Join(dir, "Shots")
}
func shot(c Config) (string, error) {
	b, e := adb(c, "exec-out", "screencap", "-p")
	if e != nil {
		return "", e
	}
	if !strings.HasPrefix(b, "\x89PNG\r\n\x1a\n") || !bytes.Contains([]byte(b), []byte("IEND")) {
		return "", fmt.Errorf("스크린샷 데이터를 받지 못했어요.")
	}
	folder := shotFolder()
	if e = os.MkdirAll(folder, 0700); e != nil {
		return "", e
	}
	name := filepath.Join(folder, "Flip_"+time.Now().Format("20060102_150405.000")+".png")
	return name, os.WriteFile(name, []byte(b), 0600)
}

var keysFor = map[int]string{1: "4", 2: "3", 3: "187", 4: "82", 5: "24", 6: "25", 7: "164", 8: "26"}

func actionLoop() {
	for {
		select {
		case <-finished:
			return
		case a := <-requests:
			mu.Lock()
			ok := run != nil && a.session == session
			mu.Unlock()
			if !ok {
				continue
			}
			if a.button == 13 {
				p, e := shot(a.c)
				if e != nil {
					note("캡처 실패 • " + e.Error())
				} else {
					note("저장 • " + p)
				}
				continue
			}
			if a.button == btnRecord {
				toggleTape(a.c)
				continue
			}
			if a.button == 10 {
				t, e := rotatePhone(a.c)
				if e != nil {
					t = "회전 실패 • " + e.Error()
				}
				note(t)
				continue
			}
			if k, ok := keysFor[a.button]; ok {
				_, e := adb(a.c, "shell", "input", "keyevent", k)
				if e != nil {
					note("조작 실패 • " + e.Error())
				}
			}
		}
	}
}

// restoreRotate is set while auto-rotate is off because of rotatePhone.
var restoreRotate bool

// rotatePhone turns the display and checks the result. The scrcpy shortcut gives control back to
// the sensor at once when auto-rotate is on, so an upright phone returns to portrait.
func rotatePhone(c Config) (string, error) {
	const query = "dumpsys window displays"
	before, e := adb(c, "shell", query)
	if e != nil {
		return "", e
	}
	wide, ok := landscape(before)
	if !ok {
		return "", errors.New("현재 화면 방향을 읽지 못했습니다.")
	}
	auto, e := adb(c, "shell", "settings", "get", "system", "accelerometer_rotation")
	if e != nil {
		return "", e
	}
	turn, name := "1", "가로"
	if wide {
		turn, name = "0", "세로"
	}
	if strings.TrimSpace(auto) == "1" {
		mu.Lock()
		restoreRotate = true
		mu.Unlock()
	}
	out, e := adbText(c, "shell", "settings put system accelerometer_rotation 0; settings put system user_rotation "+turn)
	if e != nil {
		return "", e
	}
	if strings.Contains(strings.ToLower(out), "exception") {
		return "", errors.New("휴대폰이 회전 설정 변경을 거부했습니다.")
	}
	for i := 0; i < 4; i++ {
		time.Sleep(400 * time.Millisecond)
		s, e := adb(c, "shell", query)
		if e != nil {
			return "", e
		}
		if now, ok := landscape(s); ok && now != wide {
			return name + " 화면으로 돌렸어요.", nil
		}
	}
	return "", errors.New("지금 앱이 화면 방향을 고정하고 있어 돌릴 수 없습니다.")
}

// restoreAutoRotate turns auto-rotate back on once, after mirroring or on exit.
func restoreAutoRotate() {
	mu.Lock()
	c, todo := current, restoreRotate
	restoreRotate = false
	mu.Unlock()
	if todo {
		adb(c, "shell", "settings", "put", "system", "accelerometer_rotation", "1")
	}
}
func shortcut(h uintptr, k byte, alt, shift bool) bool {
	if h != call(u, "GetForegroundWindow") || key(17) || key(18) || key(16) || key(91) || key(92) {
		return false
	}
	// Emit a complete modifier sequence in one SendInput call (x64 INPUT).
	type input struct {
		Kind, Pad uint32
		VK, Scan  uint16
		Flags     uint32
		Rest      [24]byte
	}
	list := make([]input, 0, 6)
	emit := func(v byte, f uint32) {
		list = append(list, input{Kind: 1, VK: uint16(v), Scan: uint16(call(u, "MapVirtualKeyW", uintptr(v), 0)), Flags: f})
	}
	if alt {
		emit(0xA4, 0)
	}
	if shift {
		emit(0xA0, 0)
	}
	emit(k, 0)
	emit(k, 2)
	if shift {
		emit(0xA0, 2)
	}
	if alt {
		emit(0xA4, 2)
	}
	return int(call(u, "SendInput", uintptr(len(list)), uintptr(unsafe.Pointer(&list[0])), unsafe.Sizeof(input{}))) == len(list)
}
func invoke(i int, force bool) {
	if i == 0 {
		folded = !folded
		v := "0"
		if folded {
			v = "1"
		}
		if os.WriteFile(filepath.Join(dir, "fold6"), []byte(v), 0600) != nil {
			note("접기 상태 저장 실패")
		}
		hot = -1
		return
	}
	if i == 15 {
		if call(u, "IsIconic", launcher) != 0 {
			call(u, "ShowWindowAsync", launcher, 9)
		}
		call(u, "SetForegroundWindow", launcher)
		return
	}
	mu.Lock()
	if run == nil || session != snap.sid {
		mu.Unlock()
		return
	}
	c := current
	id := session
	if c.View && i != 13 && i != 14 && i != btnRecord {
		mu.Unlock()
		note("보기 전용 모드입니다.")
		return
	}
	if i == 17 {
		state.Overlay = !state.Overlay
		placed := false
		for _, p := range cfg.Map.Points {
			placed = placed || p.Aspect > 0
		}
		text := "키 표시 꺼짐"
		if state.Overlay {
			text = "키 표시 켜짐"
			if !placed {
				text = "배치한 키가 없습니다. 실행기의 키매핑에서 배치하세요."
			} else if !state.KActive || state.Paused {
				text = "키 표시 켜짐 • 키매핑이 동작할 때 보입니다."
			}
		}
		mu.Unlock()
		note(text)
		return
	}
	if i == 11 || i == 12 || i == 16 {
		if i == 16 {
			state.Paused = !state.Paused
		} else if !c.Map.On && !c.Wheel && c.Mouse != "sdk" {
			mu.Unlock()
			note("기본 SDK 마우스로 다시 연결하세요.")
			return
		} else {
			state.Paused = false
			if i == 11 {
				state.KActive = !state.KActive
			} else {
				state.WActive = !state.WActive
			}
		}
		text := "입력 사용"
		if state.Paused {
			text = "입력 일시정지"
		} else if i == 11 {
			if state.KActive {
				text = "키매핑 켜짐"
			} else {
				text = "키매핑 꺼짐"
			}
		} else if i == 12 {
			if state.WActive {
				text = "휠 줌 켜짐"
			} else {
				text = "휠 줌 꺼짐"
			}
		}
		mu.Unlock()
		note(text)
		return
	}
	off := screenOff
	mu.Unlock()
	switch i {
	case btnDemo:
		select {
		case demoPress <- struct{}{}:
		default:
		}
	case 9, 14:
		k, alt, shift := byte('O'), true, off
		if i == 14 {
			k = 122
			alt = false
			shift = false
		}
		if i == 9 && force {
			shift = true
		}
		if !shortcut(target, k, alt, shift) {
			note("미러링 창을 선택하고 보조 키를 놓아 주세요.")
			return
		}
		if i == 9 {
			mu.Lock()
			screenOff = !shift
			mu.Unlock()
		}
	default:
		select {
		case requests <- request{id, i, c}:
		default:
			note("앞선 조작을 처리 중입니다.")
		}
	}
}

var core = syscall.NewLazyDLL("kernel32.dll")
