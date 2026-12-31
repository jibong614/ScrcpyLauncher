package main

import (
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const warnTouch = "키 입력 연결이 끊겨 다시 연결하는 중입니다."
const serverPath = "/data/local/tmp/scrcpylauncher-server.jar"

var versionRE = regexp.MustCompile(`(?m)^scrcpy (\S+)`)

// wire is a second scrcpy server that shows nothing and only takes input. The scrcpy window has
// one mouse pointer; this connection can hold ten fingers at the same time.
type wire struct {
	c       Config
	version string
	mu      sync.Mutex
	conn    net.Conn
	proc    *exec.Cmd
	closed  bool
	size    point32 // current screen of the phone, as rotated
	asking  bool
	asked   time.Time
}

// tail keeps the last output of the server for an error message.
type tail struct {
	mu sync.Mutex
	b  []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.b = append(t.b, p...); len(t.b) > 600 {
		t.b = t.b[len(t.b)-600:]
	}
	return len(p), nil
}
func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.b))
}

func openWire(c Config) (*wire, error) {
	p, e := path(c)
	if e != nil {
		return nil, e
	}
	cmd := exec.Command(p, "--version")
	cmd.SysProcAttr = hidden
	cmd.Dir = filepath.Dir(p)
	out, e := cmd.Output()
	v := versionRE.FindSubmatch(out)
	if e != nil || v == nil {
		return nil, errors.New("scrcpy 버전을 읽지 못했습니다.")
	}
	w := &wire{c: c, version: string(v[1])}
	if !w.measure() {
		return nil, errors.New("휴대폰 화면 크기를 읽지 못했습니다.")
	}
	if e = w.dial(); e != nil {
		w.close()
		return nil, e
	}
	go w.keep()
	return w, nil
}

// dial starts the server on the phone and connects to it.
func (w *wire) dial() error {
	p, e := path(w.c)
	if e != nil {
		return e
	}
	folder := filepath.Dir(p)
	if _, e = adb(w.c, "push", filepath.Join(folder, "scrcpy-server"), serverPath); e != nil {
		return e
	}
	id := fmt.Sprintf("%08x", rand.Int32())
	port, e := adb(w.c, "forward", "tcp:0", "localabstract:scrcpy_"+id)
	if e != nil {
		return e
	}
	port = strings.TrimSpace(port)
	defer adb(w.c, "forward", "--remove", "tcp:"+port)
	// cleanup=false: the server of the mirroring window looks after the phone settings.
	line := "CLASSPATH=" + serverPath + " app_process / com.genymobile.scrcpy.Server " + w.version + " scid=" + id +
		" log_level=info video=false audio=false control=true tunnel_forward=true cleanup=false clipboard_autosync=false power_on=false send_device_meta=false"
	cmd := exec.Command(filepath.Join(folder, "adb.exe"), append(w.c.selectArgs(), "shell", line)...)
	cmd.SysProcAttr = hidden
	cmd.Dir = folder
	cmd.WaitDelay = time.Second
	var text tail
	cmd.Stdout, cmd.Stderr = &text, &text
	if e = cmd.Start(); e != nil {
		return e
	}
	gone := make(chan struct{})
	go func() { cmd.Wait(); close(gone) }()
	for limit := time.Now().Add(8 * time.Second); time.Now().Before(limit); {
		// adb accepts at once; the first byte tells that the server is really there.
		if conn, e := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second); e == nil {
			conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			if _, e = io.ReadFull(conn, make([]byte, 1)); e == nil {
				conn.SetReadDeadline(time.Time{})
				w.mu.Lock()
				defer w.mu.Unlock()
				if w.closed {
					conn.Close()
					cmd.Process.Kill()
					return errors.New("중지했습니다.")
				}
				w.conn, w.proc = conn, cmd
				return nil
			}
			conn.Close()
		}
		select {
		case <-gone:
			return errors.New("입력 서버가 종료됐습니다. " + text.String())
		case <-time.After(100 * time.Millisecond):
		}
	}
	cmd.Process.Kill()
	return errors.New("입력 서버가 응답하지 않습니다.")
}

// keep waits for the connection to end and restores it as long as mirroring runs.
func (w *wire) keep() {
	for {
		w.mu.Lock()
		conn := w.conn
		w.mu.Unlock()
		io.Copy(io.Discard, conn)
		w.mu.Lock()
		conn.Close()
		w.conn = nil
		w.proc.Process.Kill()
		stop := w.closed
		w.mu.Unlock()
		if stop {
			return
		}
		setWarn(warnTouch)
		for {
			time.Sleep(time.Second)
			w.mu.Lock()
			stop = w.closed
			w.mu.Unlock()
			if stop {
				return
			}
			if w.dial() == nil {
				clearWarn(warnTouch)
				break
			}
		}
	}
}
func (w *wire) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	if w.conn != nil {
		w.conn.Close() // the server on the phone ends by itself
	}
}

// send never blocks the input loop for long: a stuck connection is dropped and restored.
func (w *wire) send(b []byte) {
	if len(b) == 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.conn == nil {
		return
	}
	w.conn.SetWriteDeadline(time.Now().Add(400 * time.Millisecond))
	if _, e := w.conn.Write(b); e != nil {
		w.conn.Close()
	}
}
func (w *wire) measure() bool {
	s, _ := adb(w.c, "shell", "dumpsys", "window", "displays")
	size, ok := screenSize(s)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asking = false
	w.asked = time.Now()
	if ok {
		w.size = size
	}
	return ok
}

// screen tells the size of the phone screen for a window of cw×ch. A normal window has the shape of
// the phone, so a rotation shows at once. Otherwise the phone is asked now and then.
func (w *wire) screen(cw, ch int32, filled bool) (int32, int32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s := w.size
	if !filled && !offAspect(cw, ch, float64(s.X)/float64(s.Y)) {
		return s.X, s.Y
	}
	if !w.asking && time.Since(w.asked) > 1200*time.Millisecond {
		w.asking = true
		go w.measure()
	}
	if !filled && !offAspect(cw, ch, float64(s.Y)/float64(s.X)) {
		return s.Y, s.X
	}
	return s.X, s.Y
}
