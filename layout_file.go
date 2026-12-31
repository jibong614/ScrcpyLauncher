package main

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
)

const layoutApp = "ScrcpyLauncher"

type layoutFile struct {
	App     string
	Layouts []Layout
}

func writeLayouts(path string, list []Layout) error {
	// The picture stays here: it may show names or chats.
	list = slices.Clone(list)
	for i := range list {
		list[i].Shot = ""
	}
	b, e := json.MarshalIndent(layoutFile{layoutApp, list}, "", " ")
	if e != nil {
		return e
	}
	return os.WriteFile(path, b, 0600)
}

// readLayouts checks everything, because the file may come from someone else.
func readLayouts(path string) ([]Layout, error) {
	bad := errors.New("키 배치 파일이 아니거나 내용이 손상됐습니다.")
	s, e := os.Stat(path)
	if e != nil {
		return nil, e
	}
	if s.Size() > 4<<20 {
		return nil, bad
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var v layoutFile
	if json.Unmarshal(b, &v) != nil || v.App != layoutApp || len(v.Layouts) == 0 || len(v.Layouts) > 50 {
		return nil, bad
	}
	for i := range v.Layouts {
		l := &v.Layouts[i]
		l.Name = strings.TrimSpace(l.Name)
		if l.Name == "" {
			l.Name = "가져온 배치"
		}
		l.Shot = ""
		if !l.Map.valid() || len([]rune(l.Name)) > 40 || l.App != "" && !packageRE.MatchString(l.App) || len([]rune(l.AppName)) > 200 {
			return nil, bad
		}
		for _, p := range l.Map.Points {
			if p.X < 0 || p.X > 1 || p.Y < 0 || p.Y > 1 || p.Aspect < 0 || p.Aspect > 10 {
				return nil, bad
			}
		}
	}
	return v.Layouts, nil
}

// fileName drops the characters that Windows does not allow in a name.
func fileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, s)
	return "키 배치 - " + strings.TrimRight(s, " .") + ".json"
}

// nextLayout returns the layout after the current one, or -1 when there is only one.
func nextLayout(c Config) int {
	if len(c.Layouts) < 2 {
		return -1
	}
	return (c.Layout + 1) % len(c.Layouts)
}
