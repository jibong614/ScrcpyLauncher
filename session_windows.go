package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
		evalPage(fmt.Sprintf("cycleLayout(%d)", i))
	}
	note(text)
}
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
