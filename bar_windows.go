package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var gd = syscall.NewLazyDLL("gdi32.dll")
var target, bar, tip, normal, small uintptr
var folded bool
var hot = -1
var geom layout
var hoverTime, hideTime time.Time
var toast, caption string
var barDone = make(chan struct{})

type snapshot struct {
	sid, pid                                   int
	metrics, view, paused, mapping, wheel, off bool
	overlay, recording                         bool
	demo                                       int
	fps                                        string
	h                                          health
}

var snap snapshot
var cells []int // the button of every cell of the strip; used by the toolbar thread only
var labels = []string{"툴바 접기", "뒤로 가기", "홈 화면", "최근 앱", "메뉴 • 지원 앱에서 사용", "볼륨 높이기", "볼륨 낮추기", "휴대폰 음소거 전환", "전원 • 잠금 / 깨우기", "폰 화면만 끄기 • 우클릭으로 켜기", "휴대폰 화면 회전 • 가로 / 세로", "키매핑 켜기 / 끄기", "휠 확대 · 축소 전환", "스크린샷 저장 • 사진 폴더", "전체 화면 전환", "실행기 설정 열기", "입력 일시정지 / 재개  F9", "미러링 창에 키 표시 켜기 / 끄기", "화면 녹화 시작 • 동영상 폴더에 저장", "조작 녹화 • 키 하나로 재생  F7"}

// cellID turns a result of hit into a button number; -1 and -2 stay as they are.
func cellID(i int) int {
	if i < 0 || i >= len(cells) {
		return min(i, -1)
	}
	return cells[i]
}

type winclass struct {
	Style                                    uint32
	Proc                                     uintptr
	ClassExtra, WinExtra                     int32
	Instance, Icon, Cursor, Background, Menu uintptr
	Name                                     *uint16
}
type monitor struct {
	Size         uint32
	Bounds, Work rect
	Flags        uint32
}

var work rect

func getRect(h uintptr) (r rect) { call(u, "GetWindowRect", h, uintptr(unsafe.Pointer(&r))); return }
func show(h uintptr, x, y, w, b int32) {
	call(u, "SetWindowPos", h, ^uintptr(0), uintptr(x), uintptr(y), uintptr(w), uintptr(b), 0x50)
}
func invalidate(h uintptr) { call(u, "InvalidateRect", h, 0, 0) }
func hoverLabel() string {
	if time.Now().Before(hideTime) {
		return toast
	}
	if hot == -1 && snap.demo == demoKey {
		return "재생할 키를 누르세요 • Esc 버리기"
	}
	if hot == -1 || time.Since(hoverTime) < 280*time.Millisecond {
		return ""
	}
	if hot == -2 {
		if snap.h.route == "" {
			return "미러링 FPS"
		}
		return snap.h.label()
	}
	if folded {
		return "툴바 펼치기"
	}
	if hot == 9 && snap.off {
		return "휴대폰 화면 켜기"
	}
	if hot == btnRecord && snap.recording {
		return "화면 녹화 끝내고 저장"
	}
	if hot == btnDemo && snap.demo != demoOff {
		return []string{demoOn: "조작 녹화 끝내기  F7", demoKey: "녹화한 조작 버리기"}[snap.demo]
	}
	return labels[hot]
}
func barProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x20:
		if h == veil {
			call(u, "SetCursor", 0)
			return 1
		}
	case 0x21:
		return 3
	case 0x14:
		return 1
	case 0x10:
		return 0
	case 0x0f:
		var ps [96]byte
		dc := call(u, "BeginPaint", h, uintptr(unsafe.Pointer(&ps[0])))
		if dc != 0 {
			paint(h, dc)
			call(u, "EndPaint", h, uintptr(unsafe.Pointer(&ps[0])))
		}
		return 0
	case 0x202, 0x205:
		if h == signWin {
			haltAgent()
		}
		if h == bar {
			n := cellID(geom.hit(int32(int16(l)), int32(int16(l>>16)), len(cells)))
			if n >= 0 && (m == 0x202 || n == 9) {
				invoke(n, m == 0x205)
				hoverTime = time.Now()
			}
		}
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), w, l)
}

var veil uintptr
var veilAt rect

// coverCursor puts an all but invisible window without a cursor over the game during mouse look.
func coverCursor(h uintptr) {
	var r rect
	var base point
	if h != 0 && looking.Load() == h && call(u, "GetClientRect", h, uintptr(unsafe.Pointer(&r))) != 0 && call(u, "ClientToScreen", h, uintptr(unsafe.Pointer(&base))) != 0 {
		r = rect{base.X, base.Y, r.R, r.B}
	} else {
		r = rect{}
	}
	if r == veilAt {
		return
	}
	veilAt = r
	if r.R == 0 {
		call(u, "ShowWindow", veil, 0)
		return
	}
	show(veil, r.L, r.T, r.R, r.B)
}
func barLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(barDone)
	b, _ := os.ReadFile(filepath.Join(dir, "fold6"))
	folded = string(b) == "1"
	wc := winclass{Proc: syscall.NewCallback(barProc), Instance: call(core, "GetModuleHandleW", 0), Cursor: call(u, "LoadCursorW", 0, 32649), Name: syscall.StringToUTF16Ptr("FlipSideBar6")}
	atom := call(u, "RegisterClassW", uintptr(unsafe.Pointer(&wc)))
	makeWin := func(extra uintptr) uintptr {
		return call(u, "CreateWindowExW", 0x08000088|extra, atom, 0, 0x80000000, 0, 0, 1, 1, 0, 0, wc.Instance, 0)
	}
	bar = makeWin(0)
	tip = makeWin(0x20)
	keysWin = makeWin(0x80020)
	veil = makeWin(0x80000)
	signWin = makeWin(0)
	if bar == 0 || signWin == 0 || tip == 0 || keysWin == 0 || veil == 0 {
		note("툴바를 만들지 못했습니다.")
		return
	}
	setClear(35)
	call(u, "SetLayeredWindowAttributes", veil, 0, 1, 2)
	defer func() {
		call(u, "DestroyWindow", veil)
		call(u, "DestroyWindow", signWin)
		call(gd, "DeleteObject", signFont)
		call(u, "DestroyWindow", keysWin)
		call(gd, "DeleteObject", keyFont)
		call(gd, "DeleteObject", keyFontSmall)
		call(u, "DestroyWindow", tip)
		call(u, "DestroyWindow", bar)
		call(gd, "DeleteObject", normal)
		call(gd, "DeleteObject", small)
	}()
	var msg [64]byte
	visible := false
	hideBar := func() {
		if visible {
			call(u, "ShowWindow", tip, 0)
			call(u, "ShowWindow", bar, 0)
			visible = false
			hot = -1
			caption = ""
		}
	}
	unit := int32(0)
	for {
		select {
		case <-finished:
			return
		default:
		}
		for call(u, "PeekMessageW", uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 1) != 0 {
			call(u, "DispatchMessageW", uintptr(unsafe.Pointer(&msg[0])))
		}
		watchAgent()
		mu.Lock()
		ns := snapshot{sid: session, h: battery, metrics: cfg.Monitor, view: current.View, paused: state.Paused, mapping: state.KActive, wheel: state.WActive, off: screenOff, overlay: state.Overlay, recording: state.Recording, demo: state.Demo, fps: "—"}
		order := barIDs(cfg.Bar)
		toolbar, spots, clear := cfg.Toolbar, cfg.Map, cfg.Clear
		drawKeys := ns.overlay && ns.mapping && !ns.paused && !ns.view
		if run != nil && (toolbar || drawKeys || looking.Load() != 0) {
			ns.pid = run.Process.Pid
		}
		if fields := strings.Fields(state.Fps); len(fields) > 1 {
			ns.fps = fields[1]
		}
		mu.Unlock()
		h := call(u, "GetForegroundWindow")
		coverCursor(h)
		var pid uint32
		if ns.pid != 0 && h != 0 {
			call(u, "GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
		}
		if ns.pid == 0 || int(pid) != ns.pid || call(u, "IsIconic", h) != 0 || call(u, "IsWindowVisible", h) == 0 {
			hideBar()
			hideKeys()
			time.Sleep(65 * time.Millisecond)
			continue
		}
		// Move/size occurs in a modal window loop. Do no positioning or painting until the drag ends.
		if moving(h) {
			hideBar()
			hideKeys()
			time.Sleep(45 * time.Millisecond)
			continue
		}
		target = h
		raised := false
		if drawKeys {
			setClear(clear)
			raised = showKeys(h, spots)
		} else {
			hideKeys()
		}
		if !toolbar {
			hideBar()
			time.Sleep(40 * time.Millisecond)
			continue
		}
		if ns.sid != snap.sid {
			hideTime = time.Time{}
		}
		var mi monitor
		mi.Size = uint32(unsafe.Sizeof(mi))
		call(u, "GetMonitorInfoW", call(u, "MonitorFromWindow", h, 2), uintptr(unsafe.Pointer(&mi)))
		work = mi.Work
		if work.R <= work.L || work.B <= work.T {
			time.Sleep(40 * time.Millisecond)
			continue
		}
		dpi := int32(call(u, "GetDpiForWindow", bar))
		if dpi == 0 {
			dpi = 96
		}
		newUnit := max(46, min(80, 50*dpi/96))
		if newUnit != unit {
			unit = newUnit
			call(gd, "DeleteObject", normal)
			call(gd, "DeleteObject", small)
			normal = font(unit * 29 / 100)
			small = font(unit * 23 / 100)
		}
		r := getRect(h)
		next := dock(r, work, unit, folded, ns.metrics, int32(len(order)))
		redraw := !visible || !slices.Equal(order, cells) || raised || next.W != geom.W || next.H != geom.H || next.Header != geom.Header || ns != snap
		cells = order
		if !visible || raised || next != geom {
			geom = next
			show(bar, geom.X, geom.Y, geom.W, geom.H)
			visible = true
		}
		snap = ns
		var cursor point
		call(u, "GetCursorPos", uintptr(unsafe.Pointer(&cursor)))
		at := geom.hit(cursor.X-geom.X, cursor.Y-geom.Y, len(cells))
		if folded && at > 0 {
			at = -1
		}
		n := cellID(at)
		if n != hot {
			hot = n
			hoverTime = time.Now()
			redraw = true
		}
		if redraw {
			invalidate(bar)
		}
		select {
		case t := <-notices:
			toast = t
			hideTime = time.Now().Add(2100 * time.Millisecond)
		default:
		}
		label := hoverLabel()
		if caption != label || redraw {
			caption = label
			if label == "" {
				call(u, "ShowWindow", tip, 0)
			} else {
				width := min(work.R-work.L, max(unit*3, min(11*unit, int32(len([]rune(label))+2)*unit*29/100)))
				x := geom.X - width - 5
				if x < work.L {
					x = geom.X + geom.W + 5
				}
				y := geom.Y + geom.Header
				if at >= 0 {
					_, up := geom.place(int32(at))
					y = geom.Y + up
				}
				show(tip, min(work.R-width, x), min(work.B-unit, y), width, unit*4/5)
				invalidate(tip)
			}
		}
		time.Sleep(40 * time.Millisecond)
	}
}

// GUITHREADINFO.flags includes GUI_INMOVESIZE (0x02) for both resize and move.
func moving(h uintptr) bool {
	var info struct {
		Size, Flags uint32
		Windows     [6]uintptr
		Caret       rect
	}
	info.Size = uint32(unsafe.Sizeof(info))
	thread := call(u, "GetWindowThreadProcessId", h, 0)
	return thread != 0 && call(u, "GetGUIThreadInfo", thread, uintptr(unsafe.Pointer(&info))) != 0 && info.Flags&2 != 0
}
