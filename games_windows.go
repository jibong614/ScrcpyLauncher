package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"
)

// gameChoice is sent to the page once, like a captured screen. All means that games could not be told apart.
type gameChoice struct {
	List []game
	All  bool
}

// findGames gets the app names from scrcpy, because adb only knows the package names.
func findGames(c Config) (gameChoice, error) {
	p, e := path(c)
	if e != nil {
		return gameChoice{}, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, append(c.selectArgs(), "--list-apps")...)
	cmd.Dir = filepath.Dir(p)
	cmd.SysProcAttr = hidden
	cmd.WaitDelay = 2 * time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	e = cmd.Run()
	apps := parseApps(out.String())
	if len(apps) == 0 {
		if e != nil {
			return gameChoice{}, fmt.Errorf("앱 목록을 가져오지 못했습니다. • %w", e)
		}
		return gameChoice{}, errors.New("설치한 앱을 찾지 못했습니다.")
	}
	// Ask in parts, so a phone with many apps stays within the adb time limit.
	modes := ""
	for i := 0; i < len(apps); i += 60 {
		s, e := adbText(c, "shell", modesCommand(apps[i:min(i+60, len(apps))]))
		if e != nil {
			return gameChoice{apps, true}, nil
		}
		modes += s
	}
	list, ok := onlyGames(apps, modes)
	return gameChoice{list, !ok}, nil
}
