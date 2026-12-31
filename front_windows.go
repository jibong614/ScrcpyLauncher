package main

import (
	"bufio"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"time"
)

// asker keeps one adb shell open, which is much lighter than a new process for each question.
type asker struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out chan string
}

func openAsker(c Config) (*asker, error) {
	p, e := path(c)
	if e != nil {
		return nil, e
	}
	cmd := exec.Command(filepath.Join(filepath.Dir(p), "adb.exe"), append(c.selectArgs(), "shell", frontQuery)...)
	cmd.Dir = filepath.Dir(p)
	cmd.SysProcAttr = hidden
	in, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	a := &asker{cmd, in, make(chan string, 1)}
	go func() {
		s := bufio.NewScanner(out)
		s.Split(frontScan)
		for s.Scan() {
			a.out <- s.Text()
		}
		close(a.out)
		cmd.Wait()
	}()
	return a, nil
}
func (a *asker) ask() (string, error) {
	if _, e := io.WriteString(a.in, "\n"); e != nil {
		return "", e
	}
	select {
	case s, ok := <-a.out:
		if !ok {
			return "", io.EOF
		}
		return s, nil
	case <-time.After(5 * time.Second):
		return "", errors.New("timeout")
	}
}
func (a *asker) close() {
	a.in.Close()
	a.cmd.Process.Kill()
	for range a.out {
	}
}

// frontLoop picks the layout of the game that comes to the front. The phone is asked only while
// mirroring runs and a layout has a game.
func frontLoop() {
	var a *asker
	var f follower
	id := 0
	stop := func() {
		if a != nil {
			a.close()
			a = nil
		}
	}
	defer stop()
	for {
		select {
		case <-finished:
			return
		case <-time.After(2 * time.Second):
		}
		mu.Lock()
		now, c, yes := session, current, run != nil && !current.View && hasApps(cfg)
		mu.Unlock()
		if !yes || now != id {
			stop()
			f = follower{}
			id = now
		}
		if !yes {
			continue
		}
		if a == nil {
			var e error
			if a, e = openAsker(c); e != nil {
				a = nil
				continue
			}
		}
		s, e := a.ask()
		if e != nil {
			stop()
			continue
		}
		mu.Lock()
		i, text := -1, ""
		if run != nil && session == id {
			if i = f.next(cfg, frontApp(s)); i >= 0 {
				text = "키 배치 • " + cfg.Layouts[i].Name + " (게임에 맞춰 바꿈)"
			}
		}
		mu.Unlock()
		if i >= 0 {
			pageLayout(i)
			note(text)
		}
	}
}

// findFront names the app the user has opened on the phone.
func findFront(c Config) (game, error) {
	s, e := adb(c, "shell", "dumpsys window displays")
	if e != nil {
		return game{}, e
	}
	id := frontApp(s)
	apps, e := findApps(c, false)
	if e != nil {
		return game{}, e
	}
	for _, a := range apps {
		if a.ID == id {
			return a, nil
		}
	}
	return game{}, errors.New("휴대폰에 게임이 켜져 있지 않습니다. 게임을 켠 뒤 다시 누르세요.")
}
