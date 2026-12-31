package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// evalPage runs a script in the settings page, also while its window is hidden.
var evalPage = func(string) {}

// switchLayout moves on to the next layout. The page owns the settings, so it makes the change.
func switchLayout() {
	mu.Lock()
	i, text := nextLayout(cfg), "저장된 배치가 하나뿐입니다."
	if i >= 0 {
		text = "키 배치 • " + cfg.Layouts[i].Name
	}
	mu.Unlock()
	if i >= 0 {
		pageLayout(i)
	}
	note(text)
}
func pageLayout(i int) { evalPage(fmt.Sprintf("cycleLayout(%d)", i)) }
func recordFolder() string {
	if home, e := os.UserHomeDir(); e == nil {
		return filepath.Join(home, "Videos", "Flip")
	}
	return filepath.Join(dir, "Videos")
}

// recordFile names the next recording. MKV stays playable when scrcpy is cut off; MP4 does not.
func recordFile() (string, error) {
	folder := recordFolder()
	if e := os.MkdirAll(folder, 0700); e != nil {
		return "", e
	}
	return filepath.Join(folder, "Flip_"+time.Now().Format("20060102_150405.000")+".mkv"), nil
}

// tape is a recording started from the toolbar: a second scrcpy that only writes a file.
type tape struct {
	cmd  *exec.Cmd
	stop bool
	done chan struct{}
}

var taping *tape // guarded by mu
var tapeAll bool // the mirroring window itself records, from start to end; guarded by mu

func toggleTape(c Config) {
	mu.Lock()
	t, whole := taping, tapeAll
	mu.Unlock()
	switch {
	case t != nil:
		note("녹화를 저장하는 중입니다.")
		t.finish()
	case whole:
		note("연결할 때 시작한 녹화입니다. 연결을 종료하면 저장됩니다.")
	default:
		if e := startTape(c); e != nil {
			note("녹화 실패 • " + e.Error())
		}
	}
}
func startTape(c Config) error {
	p, e := path(c)
	if e != nil {
		return e
	}
	video, e := recordFile()
	if e != nil {
		return e
	}
	cmd := exec.Command(p, c.tapeArgs(video)...)
	cmd.Dir = filepath.Dir(p)
	cmd.SysProcAttr = hidden
	var text tail
	cmd.Stdout, cmd.Stderr = &text, &text
	// A process that ignores Ctrl+C hands that on to its children, and scrcpy ends with Ctrl+C.
	call(core, "SetConsoleCtrlHandler", 0, 0)
	t := &tape{cmd: cmd, done: make(chan struct{})}
	mu.Lock()
	if run == nil {
		mu.Unlock()
		return errors.New("미러링이 끝났습니다.")
	}
	if e = cmd.Start(); e != nil {
		mu.Unlock()
		return e
	}
	taping = t
	state.Recording = true
	mu.Unlock()
	note("녹화를 시작했습니다. 다시 누르면 저장됩니다.")
	go func() {
		cmd.Wait()
		saved := finishRecord(video)
		mu.Lock()
		taping = nil
		state.Recording = tapeAll
		asked := t.stop
		mu.Unlock()
		close(t.done)
		switch {
		case saved != "":
			note("녹화 저장 • " + saved)
		case !asked:
			note("녹화 실패 • " + lastLine(text.String()))
		default:
			note("녹화한 내용이 없습니다.")
		}
	}()
	return nil
}

// lastLine finds the last error scrcpy printed.
func lastLine(s string) string {
	for _, l := range slices.Backward(strings.Split(s, "\n")) {
		if _, text, ok := strings.Cut(l, "ERROR: "); ok {
			return strings.TrimSpace(text)
		}
	}
	return "녹화 프로그램이 종료됐습니다."
}

var consoleMu sync.Mutex

// finish sends Ctrl+C to the console of the recorder, so it completes the file, and waits for it.
func (t *tape) finish() {
	mu.Lock()
	again := t.stop
	t.stop = true
	mu.Unlock()
	if !again {
		consoleMu.Lock()
		call(core, "SetConsoleCtrlHandler", 0, 1) // the signal reaches this process too
		if call(core, "AttachConsole", uintptr(t.cmd.Process.Pid)) != 0 {
			call(core, "GenerateConsoleCtrlEvent", 0, 0)
			select {
			case <-t.done:
			case <-time.After(300 * time.Millisecond):
			}
			call(core, "FreeConsole")
		}
		consoleMu.Unlock()
	}
	select {
	case <-t.done:
	case <-time.After(12 * time.Second):
		t.cmd.Process.Kill()
		<-t.done
	}
}

// leave completes a recording before the program ends. A mirroring window whose input goes through
// this program would only show the picture from then on, so it is closed as well.
func leave() {
	mu.Lock()
	t, pid := taping, 0
	if run != nil && fingers != nil {
		pid = run.Process.Pid
	}
	mu.Unlock()
	if t != nil {
		t.finish()
	}
	if pid != 0 {
		closeWindow(pid)
	}
}

// finishRecord returns the path if something was recorded and drops an empty file.
func finishRecord(video string) string {
	if video == "" {
		return ""
	}
	s, e := os.Stat(video)
	if e != nil {
		return ""
	}
	if s.Size() == 0 {
		os.Remove(video)
		return ""
	}
	return video
}

// dropped: scrcpy exits with 2 only when the phone disconnects during a session.
func dropped(e error) bool {
	var exit *exec.ExitError
	return errors.As(e, &exit) && exit.ExitCode() == 2
}

var retryWait, retryLimit = 3 * time.Second, 2 * time.Minute

// retryID marks the newest reconnect loop, so an older one that is still asleep gives up. Guarded by mu.
var retryID int

// endRetry needs mu. The new ID also tells an attempt that is under way that it was cancelled.
func endRetry(text string) {
	retryID++
	state.Retry = false
	state.Note = text
	state.Rev++
	go restoreAutoRotate()
}

// reconnect starts mirroring again with the current settings on the phone that was lost.
func reconnect(id int, last Config) {
	limit := time.Now().Add(retryLimit)
	for n := 1; ; n++ {
		select {
		case <-finished:
			return
		case <-time.After(retryWait):
		}
		mu.Lock()
		if !state.Retry || id != retryID {
			mu.Unlock()
			return
		}
		if !cfg.Retry {
			endRetry("재연결을 중지했습니다.")
			mu.Unlock()
			return
		}
		if state.Busy {
			mu.Unlock()
			continue
		}
		state.Busy = true
		state.Note = fmt.Sprintf("연결이 끊겨 다시 연결하는 중… (%d번째 시도)", n)
		state.Rev++
		v := cfg
		v.Path, v.Serial, v.Route = last.Path, last.Serial, last.Route
		mu.Unlock()

		text, e := task(v, "start", wireless{})

		mu.Lock()
		state.Busy = false
		state.Rev++
		if e == nil {
			stop := id != retryID
			if !stop {
				state.Note = "다시 연결했습니다. " + text
			}
			mu.Unlock()
			if stop {
				task(v, "stop", wireless{})
			}
			return
		}
		if id == retryID && time.Now().After(limit) {
			endRetry("작업 실패 • 다시 연결하지 못했습니다. 휴대폰과 연결 상태를 확인하세요.")
		}
		mu.Unlock()
	}
}
