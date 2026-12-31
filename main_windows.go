package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	web "github.com/jchv/go-webview2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// version is shown only inside the program; the file name does not carry it.
// It is a variable only so that a test build can set it.
var version = "1.8.0"

//go:embed ui.html
var ui string

//go:embed NOTICE.txt
var notice []byte
var dir string
var mu sync.Mutex
var cfg Config
var run *exec.Cmd
var current Config
var fingers *wire // guarded by mu; nil when keys use the mouse pointer of the window
var state struct {
	Phones                                  []device
	ConnectedID, Model                      string
	KActive, WActive, Busy, Running, Paused bool
	Recording, Retry                        bool
	Overlay, Hands                          bool
	Demo                                    int // see demoOff
	Note, Result, Image, Fps, Info, Warn    string
	Wireless                                string
	Games                                   *gameChoice
	Front                                   *game  // the app on the phone, for the current layout
	Shot                                    string // name of Image
	Newer                                   string // version offered as an update
	Percent                                 int    // of its download
	AILive, AIHalted                        bool   // an AI agent is at work, or was stopped by the user
	Apps                                    []game // for the list of apps an agent may use
	Rev                                     int
}
var finished = make(chan struct{})
var hidden = &syscall.SysProcAttr{CreationFlags: 0x08000000}
var u = syscall.NewLazyDLL("user32.dll")

type dllKey struct {
	d *syscall.LazyDLL
	n string
}

var cached sync.Map

// Callers pass addresses of locals as uintptr. The directive moves them to the
// heap and keeps them alive, so a growing stack cannot leave Windows a stale one.
//
//go:uintptrescapes
func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	key := dllKey{d, n}
	p, ok := cached.Load(key)
	if !ok {
		p, _ = cached.LoadOrStore(key, d.NewProc(n))
	}
	r, _, _ := p.(*syscall.LazyProc).Call(a...)
	return r
}

// dialog asks for a file to open, or to save when name is given. ext has no dot.
func dialog(win uintptr, filter, ext, name string) string {
	type ofn struct {
		Size                                 uint32
		Owner, Instance                      uintptr
		Filter                               *uint16
		Custom                               uintptr
		MaxCustom, FilterIndex               uint32
		File                                 *uint16
		MaxFile                              uint32
		FileTitle                            uintptr
		MaxFileTitle                         uint32
		InitialDir, Title                    uintptr
		Flags                                uint32
		FileOffset, FileExtension            uint16
		DefExt                               *uint16
		CustomData, Hook, Template, Reserved uintptr
		Reserved2, FlagsEx                   uint32
	}
	b := make([]uint16, 32768)
	copy(b[:len(b)-1], utf16.Encode([]rune(name)))
	f := utf16.Encode([]rune(filter + "\x00\x00"))
	proc, flags := "GetOpenFileNameW", uint32(0x81808)
	if name != "" {
		proc, flags = "GetSaveFileNameW", 0x8080A // asks before overwriting
	}
	o := ofn{Size: uint32(unsafe.Sizeof(ofn{})), Owner: win, Filter: &f[0], File: &b[0], MaxFile: uint32(len(b)), Flags: flags, DefExt: syscall.StringToUTF16Ptr(ext)}
	r := call(syscall.NewLazyDLL("comdlg32.dll"), proc, uintptr(unsafe.Pointer(&o)))
	if r != 0 {
		return syscall.UTF16ToString(b)
	}
	return ""
}

const layoutFilter = "키 배치 (*.json)\x00*.json"

func path(c Config) (string, error) {
	p := strings.Trim(strings.TrimSpace(c.Path), "\"")
	if !filepath.IsAbs(p) {
		return "", errors.New("scrcpy.exe의 전체 경로를 지정하세요.")
	}
	if !strings.EqualFold(filepath.Base(p), "scrcpy.exe") {
		p = filepath.Join(p, "scrcpy.exe")
	}
	if s, e := os.Stat(p); e != nil || s.IsDir() {
		return "", errors.New("경로에서 scrcpy.exe를 찾지 못했습니다.")
	}
	return p, nil
}
func adb(c Config, args ...string) (string, error) {
	out, _, e := adbRun(c, args...)
	return out, e
}

// adbText adds stderr: some commands report failures there and still exit with 0.
func adbText(c Config, args ...string) (string, error) {
	out, errout, e := adbRun(c, args...)
	return out + errout, e
}

// gameList: Android 14 renamed "list" to "list-configs".
func gameList(c Config) (string, error) {
	b, e := adbText(c, "shell", "cmd", "game", "list-configs", c.App)
	text := b
	if e != nil {
		text = e.Error()
	}
	if strings.Contains(strings.ToLower(text), "unknown command") {
		return adbText(c, "shell", "cmd", "game", "list", c.App)
	}
	return b, e
}
func adbRun(c Config, args ...string) (string, string, error) {
	return adbFor(12*time.Second, c, args...)
}
func adbFor(limit time.Duration, c Config, args ...string) (string, string, error) {
	p, e := path(c)
	if e != nil {
		return "", "", e
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(p), "adb.exe"), append(c.selectArgs(), args...)...)
	cmd.SysProcAttr = hidden
	cmd.Dir = filepath.Dir(p)
	// A child holding the pipes open must not block past the timeout.
	cmd.WaitDelay = 2 * time.Second
	var errout bytes.Buffer
	cmd.Stderr = &errout
	data, e := cmd.Output()
	if e != nil {
		return "", "", fmt.Errorf("ADB • %s %s %s", e, strings.TrimSpace(errout.String()), string(data[:min(len(data), 220)]))
	}
	return string(data), errout.String(), nil
}
func task(c Config, op string, x wireless) (string, error) {
	switch op {
	case "wifiusb", "wificonnect", "wifioff", "wifipair":
		return wifiTask(c, op, x)
	case "stop":
		mu.Lock()
		defer mu.Unlock()
		if run != nil {
			proc, wait := run.Process, 3*time.Second
			if state.Recording {
				wait = 15 * time.Second // scrcpy still has to finish the video file
			}
			if !closeWindow(proc.Pid) {
				proc.Kill()
			} else {
				go func() {
					time.Sleep(wait)
					mu.Lock()
					defer mu.Unlock()
					if run != nil && run.Process == proc {
						proc.Kill()
					}
				}()
			}
		}
		return "미러링을 종료합니다.", nil
	case "shots":
		folder := shotFolder()
		if e := os.MkdirAll(folder, 0700); e != nil {
			return "", e
		}
		return "스크린샷 폴더 열기", exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), folder).Start()
	case "records":
		folder := recordFolder()
		if e := os.MkdirAll(folder, 0700); e != nil {
			return "", e
		}
		return "녹화 폴더 열기", exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), folder).Start()
	case "license":
		p := filepath.Join(dir, "NOTICE.txt")
		if e := os.WriteFile(p, notice, 0600); e != nil {
			return "", e
		}
		return "", exec.Command(filepath.Join(os.Getenv("SystemRoot"), "system32", "notepad.exe"), p).Start()
	case "log":
		return "", exec.Command(filepath.Join(os.Getenv("SystemRoot"), "system32", "notepad.exe"), filepath.Join(dir, "flip.log")).Start()
	}
	mu.Lock()
	running := run != nil
	mu.Unlock()
	if op == "start" && running {
		return "", errors.New("이미 연결되어 있어요.")
	}
	// Attach the wireless phone first. Names found by mDNS are attached by adb itself.
	if c.Route == "wifi" && c.Serial != "" && !running && !strings.Contains(c.Serial, "_adb-tls-") {
		addr, e := wifiAddr(c.Serial, "5555")
		if e != nil {
			return "", e
		}
		if e = wifiConnect(c, addr); e != nil {
			return "", e
		}
		c.Serial = addr
		pickWireless(addr)
	}
	id, e := adb(c, "get-serialno")
	if e != nil {
		if c.Route == "wifi" && c.Serial == "" {
			return "", errors.New("휴대폰의 무선 주소를 입력하세요.")
		}
		if strings.Contains(e.Error(), "more than one") {
			return "", errors.New("휴대폰이 여러 대입니다. 연결 탭에서 기기를 선택하세요.")
		}
		return "", e
	}
	c.Serial = strings.TrimSpace(id)
	if c.Serial == "" || c.Serial == "unknown" || !c.valid() {
		return "", errors.New("USB 연결과 디버깅 승인을 확인하세요.")
	}
	switch op {
	case "start":
		model, _ := adb(c, "shell", "getprop", "ro.product.model")
		model = strings.TrimSpace(model)
		p, _ := path(c)
		var hand *wire
		weak := ""
		if c.separate() {
			var e error
			if hand, e = openWire(c); e != nil {
				weak = " 여러 키 동시 입력은 준비하지 못해 한 번에 하나씩 눌립니다. (" + e.Error() + ")"
			}
		}
		up := false
		defer func() {
			if !up && hand != nil {
				hand.close()
			}
		}()
		args, e := c.args(hand != nil)
		if e != nil {
			return "", e
		}
		video := ""
		if c.Record {
			if video, e = recordFile(); e != nil {
				return "", e
			}
			args = append(args, "--record="+video)
		}
		f, e := os.OpenFile(filepath.Join(dir, "flip.log"), os.O_RDWR|os.O_TRUNC|os.O_CREATE, 0600)
		if e != nil {
			return "", e
		}
		cmd := exec.Command(p, args...)
		cmd.Dir = filepath.Dir(p)
		cmd.SysProcAttr = hidden
		cmd.Stdout = f
		cmd.Stderr = f
		if e = cmd.Start(); e != nil {
			f.Close()
			return "", e
		}
		mu.Lock()
		current = c
		up = true
		fingers = hand
		state.Hands = hand != nil
		state.KActive = c.Map.On
		state.WActive = c.Wheel
		state.Overlay = c.Overlay
		state.Info = ""
		session++
		screenOff = c.Off && !c.View
		lastFPS = time.Time{}
		run = cmd
		state.Running = true
		tapeAll = video != ""
		state.Recording = tapeAll || taping != nil
		state.Retry = false
		state.ConnectedID = c.Serial
		state.Model = model
		state.Fps = ""
		state.Paused = false
		state.Warn = ""
		mu.Unlock()
		go watch(cmd, f, video)
		return "미러링을 시작합니다. F9로 키매핑과 휠을 일시정지하고, F8로 배치를 바꿀 수 있어요." + weak, nil
	case "capture":
		b, e := adb(c, "exec-out", "screencap", "-p")
		if e != nil {
			return "", e
		}
		if !strings.HasPrefix(b, "\x89PNG") {
			return "", errors.New("화면을 불러오지 못했습니다. 휴대폰 화면을 켜고 다시 시도하세요.")
		}
		pic, e := toJPEG([]byte(b))
		if e != nil {
			return "", errors.New("화면을 불러오지 못했습니다. 다시 시도하세요.")
		}
		// Without a file the picture still shows, only not without the phone.
		name, e := keepShot(dir, pic)
		if e != nil {
			name = ""
		}
		mu.Lock()
		state.Image = base64.StdEncoding.EncodeToString(pic)
		state.Shot = name
		mu.Unlock()
		return "휴대폰 화면을 불러왔어요. 키를 선택하고 화면을 클릭하세요.", nil
	case "front":
		v, e := findFront(c)
		if e != nil {
			return "", e
		}
		mu.Lock()
		state.Front = &v
		mu.Unlock()
		return "이 배치를 쓸 게임 • " + v.Name + " • 이 게임을 켜면 자동으로 바뀝니다.", nil
	case "apps":
		v, e := findApps(c, true)
		if e != nil {
			return "", e
		}
		mu.Lock()
		state.Apps = v
		mu.Unlock()
		return fmt.Sprintf("앱 %d개를 찾았어요. AI에게 맡길 앱을 고르세요.", len(v)), nil
	case "games":
		v, e := findGames(c)
		if e != nil {
			return "", e
		}
		mu.Lock()
		state.Games = &v
		mu.Unlock()
		if v.All {
			return "이 휴대폰은 게임을 구분해 주지 않아 설치한 앱을 모두 보여 줍니다.", nil
		}
		return fmt.Sprintf("게임 %d개를 찾았어요.", len(v.List)), nil
	case "scale", "check", "reset":
		if c.App == "" {
			return "", errors.New("게임 찾기로 게임을 먼저 고르세요.")
		}
		if op == "scale" || op == "reset" {
			// 2 = performance. Android 14+ accepts only the number here.
			args := []string{"shell", "cmd", "game", "set", "--mode", "2", "--downscale", scaleArg(c.Scale), c.App}
			if op == "reset" {
				args = []string{"shell", "cmd", "game", "reset", "--mode", "performance", c.App}
			}
			b, e := adbText(c, args...)
			if e != nil {
				return "", e
			}
			if refused(b) {
				return "", errors.New("기기가 요청을 거부했습니다. " + b)
			}
			if op == "scale" {
				b, e = adbText(c, "shell", "cmd", "game", "mode", "performance", c.App)
				if e != nil {
					return "", fmt.Errorf("성능 모드 전환 실패 • %w", e)
				}
				if refused(b) {
					return "", errors.New("성능 모드 전환 실패 • " + b)
				}
			}
		}
		b, e := gameList(c)
		if e != nil {
			return "", e
		}
		title := fmt.Sprintf("%s • %d%% 등록 확인 안 됨", c.AppName, c.Scale)
		if scaleResult(b, c.Scale) {
			title = fmt.Sprintf("%s • %d%% 설정 등록됨 • 게임을 다시 실행해 확인하세요.", c.AppName, c.Scale)
		}
		if op == "reset" {
			title = c.AppName + " • 원래 해상도로 되돌리기 요청 완료 • 게임을 다시 실행하세요."
		}
		return title + "\n" + b, nil
	}
	return "", errors.New("지원하지 않는 작업")
}
func watch(c *exec.Cmd, f *os.File, video string) {
	done := make(chan struct{})
	go func() {
		var pos int64
		for {
			select {
			case <-done:
				return
			case <-time.After(time.Second):
				b := make([]byte, 8192)
				n, _ := f.ReadAt(b, pos)
				pos += int64(n)
				if t := fpsLine(b[:n]); t != "" {
					mu.Lock()
					if run == c {
						state.Fps = t
						lastFPS = time.Now()
					}
					mu.Unlock()
				}
			}
		}
	}()
	e := c.Wait()
	close(done)
	f.Close()
	saved := finishRecord(video)
	mu.Lock()
	defer mu.Unlock()
	run = nil
	if fingers != nil {
		fingers.close()
		fingers = nil
	}
	state.Hands = false
	state.Running = false
	tapeAll = false
	state.Recording = taping != nil
	if taping != nil {
		go taping.finish()
	}
	state.ConnectedID = ""
	state.Model = ""
	state.Fps = ""
	state.Warn = ""
	state.Paused = false
	state.Note = "미러링 종료"
	if e != nil {
		state.Note = "연결이 종료됐습니다. 고급에서 로그를 확인하세요."
	}
	if saved != "" {
		state.Note += " • 녹화 저장: " + saved
	}
	if dropped(e) && cfg.Retry {
		// Auto-rotate is restored after the last session, when the phone can be reached.
		state.Note = "연결이 끊겨 다시 연결합니다."
		state.Retry = true
		retryID++
		go reconnect(retryID, current)
	} else {
		go restoreAutoRotate()
	}
	state.Rev++
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		runMCP()
		return
	}
	runtime.LockOSThread()
	finishUpdate(os.Args)
	base, _ := os.UserConfigDir()
	dir = filepath.Join(base, "ScrcpyLauncher")
	os.MkdirAll(dir, 0700)
	cfg = load(dir)
	w := web.NewWithOptions(web.WebViewOptions{AutoFocus: true, DataPath: filepath.Join(dir, "web6"), WindowOptions: web.WindowOptions{Title: "Scrcpy Launcher " + version, IconId: 101, Width: 1060, Height: 765, Center: true}})
	if w == nil {
		call(u, "MessageBoxW", 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Microsoft Edge WebView2 Runtime 설치를 확인해 주세요."))), 0, 16)
		return
	}
	defer w.Destroy()
	token := make([]byte, 24)
	rand.Read(token)
	secret := fmt.Sprintf("%x", token)
	w.Bind("bridge", func(auth, op string, c Config, x wireless) (any, error) {
		if auth != secret {
			return nil, errors.New("권한 오류")
		}
		if op == "pick" {
			return dialog(uintptr(w.Window()), "scrcpy.exe\x00scrcpy.exe", "exe", ""), nil
		}
		if op == "export" {
			if !c.valid() || c.Layout >= len(c.Layouts) {
				return nil, errors.New("설정값을 확인하세요.")
			}
			l := c.Layouts[c.Layout]
			p := dialog(uintptr(w.Window()), layoutFilter, "json", fileName(l.Name))
			if p == "" {
				return false, nil
			}
			return true, writeLayouts(p, []Layout{l})
		}
		if op == "import" {
			p := dialog(uintptr(w.Window()), layoutFilter, "json", "")
			if p == "" {
				return nil, nil
			}
			return readLayouts(p)
		}
		if op == "changes" {
			page := syscall.StringToUTF16Ptr(releasePage)
			call(syscall.NewLazyDLL("shell32.dll"), "ShellExecuteW", 0, 0, uintptr(unsafe.Pointer(page)), 0, 0, 1)
			return true, nil
		}
		if op == "screen" {
			if !c.valid() || c.Layout >= len(c.Layouts) {
				return "", nil
			}
			return base64.StdEncoding.EncodeToString(readShot(dir, c.Layouts[c.Layout].Shot)), nil
		}
		if op == "where" {
			_, e := path(c)
			return e == nil, nil
		}
		mu.Lock()
		defer mu.Unlock()
		switch op {
		case "init":
			exe, _ := os.Executable()
			return map[string]any{"c": cfg, "keys": names, "bar": barOrder, "exe": exe}, nil
		case "aihalt":
			go haltAgent()
			return true, nil
		case "airesume":
			state.AIHalted = false
			state.Note = "AI 조작을 다시 허용했어요."
			state.Rev++
			return true, nil
		case "poll":
			v := state
			state.Image = ""
			state.Wireless = ""
			state.Games = nil
			state.Front = nil
			state.Apps = nil
			return v, nil
		case "save":
			if !c.valid() {
				return nil, errors.New("설정값을 확인하세요.")
			}
			if cfg.Theme != c.Theme {
				titleTheme(uintptr(w.Window()), c.Theme)
			}
			b, _ := json.Marshal(c)
			p := filepath.Join(dir, "flip6.json")
			if e := os.WriteFile(p+".tmp", b, 0600); e != nil {
				return nil, e
			}
			if e := os.Rename(p+".tmp", p); e != nil {
				return nil, e
			}
			if run != nil {
				// Same rule as the toolbar: both features need the SDK mouse.
				ready := current.Map.On || current.Wheel || current.Mouse == "sdk"
				if cfg.Map.On != c.Map.On {
					state.KActive = c.Map.On && ready
				}
				if cfg.Wheel != c.Wheel {
					state.WActive = c.Wheel && ready
				}
				if cfg.Overlay != c.Overlay {
					state.Overlay = c.Overlay
				}
				if !ready && (c.Map.On && !cfg.Map.On || c.Wheel && !cfg.Wheel) {
					state.Note = "기본 SDK 마우스로 다시 연결하세요."
					state.Rev++
				}
			}
			if !slices.Equal(cfg.shots(), c.shots()) {
				dropShots(dir, c, state.Shot)
			}
			if slices.Contains(c.shots(), state.Shot) {
				state.Shot = "" // from now on the layouts keep it
			}
			cfg = c
			if e := agentServe(c.AI); e != nil && c.AI {
				return nil, fmt.Errorf("AI 조작을 준비하지 못했습니다. %w", e)
			}
			return true, nil
		}
		if op == "stop" && state.Retry {
			endRetry("재연결을 중지했습니다.")
			return true, nil
		}
		if state.Busy {
			return nil, errors.New("이전 작업이 끝나면 다시 시도하세요.")
		}
		if op == "update" && (run != nil || state.Retry || latest.URL == "") {
			return nil, errors.New("미러링을 종료한 뒤 업데이트하세요.")
		}
		state.Busy = true
		state.Result = ""
		state.Note = "처리 중…"
		state.Rev++
		v := cfg
		if run != nil && op != "start" {
			v.Path = current.Path
			v.Serial = current.Serial
		}
		if op == "update" {
			go func(r release) {
				e := applyUpdate(r, func(n int) {
					mu.Lock()
					state.Percent = n
					mu.Unlock()
				})
				if e == nil {
					// The new version is already waiting for this one to close.
					w.Dispatch(w.Terminate)
					return
				}
				mu.Lock()
				defer mu.Unlock()
				state.Busy = false
				state.Percent = 0
				state.Rev++
				state.Note = "업데이트 실패 • " + e.Error()
			}(latest)
			return true, nil
		}
		go func() {
			b, e := task(v, op, x)
			mu.Lock()
			defer mu.Unlock()
			state.Busy = false
			state.Rev++
			if e != nil {
				state.Note = "작업 실패 • " + e.Error()
				state.Result = state.Note
				return
			}
			if op == "scale" || op == "reset" || op == "check" {
				state.Result = b
				state.Note = strings.Split(b, "\n")[0]
			} else {
				state.Note = b
			}
		}()
		return true, nil
	})
	launcher = uintptr(w.Window())
	evalPage = func(s string) { w.Dispatch(func() { w.Eval(s) }) }
	go scanPhones()
	go barLoop()
	go statsLoop()
	go frontLoop()
	go actionLoop()
	go inputLoop()
	go checkUpdate()
	mu.Lock()
	os.Remove(doorPath()) // left over from a crash
	agentServe(cfg.AI)
	mu.Unlock()
	w.SetHtml(strings.NewReplacer("TOKEN_HERE", secret, "VERSION_HERE", version, "THEME_HERE", cfg.Theme).Replace(ui))
	w.Run()
	mu.Lock()
	agentServe(false)
	mu.Unlock()
	leave()
	close(finished)
	select {
	case <-barDone:
	case <-time.After(400 * time.Millisecond):
	}
	select {
	case <-released:
	case <-time.After(300 * time.Millisecond):
	}
	restoreAutoRotate()
}

// closeCb asks every visible window of a process to close. The input method can put small windows
// of its own in front of the scrcpy window, so stopping at the first one is not enough.
// closeCb asks every visible window of a process to close. The input method can put small windows
// of its own in front of the scrcpy window, so stopping at the first one is not enough.
var closeCb = syscall.NewCallback(func(h, pid uintptr) uintptr {
	var p uint32
	call(u, "GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&p)))
	if uintptr(p) == pid && call(u, "IsWindowVisible", h) != 0 && call(u, "PostMessageW", h, 0x10, 0, 0) != 0 {
		closed++
	}
	return 1
})
var closed int // windows found by closeCb; closeMu keeps two searches apart
var closeMu sync.Mutex

func closeWindow(pid int) bool {
	closeMu.Lock()
	defer closeMu.Unlock()
	closed = 0
	call(u, "EnumWindows", closeCb, uintptr(pid))
	return closed > 0
}

// titleTheme colours the title bar of the settings window like its page.
func titleTheme(h uintptr, theme string) {
	dark := uint32(0)
	if theme == "dark" {
		dark = 1
	}
	syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(h, 20, uintptr(unsafe.Pointer(&dark)), 4)
}
func scanPhones() {
	for {
		mu.Lock()
		c := cfg
		active := run != nil
		mu.Unlock()
		if active {
			select {
			case <-finished:
				return
			case <-time.After(time.Second):
			}
			continue
		}
		c.Serial = ""
		c.Route = "auto"
		d, e := adb(c, "devices", "-l")
		var list []device
		if e == nil {
			list = devices(d)
		}
		mu.Lock()
		state.Phones = list
		mu.Unlock()
		select {
		case <-finished:
			return
		case <-time.After(4 * time.Second):
		}
	}
}
