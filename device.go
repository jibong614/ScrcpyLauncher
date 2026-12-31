package main

import (
	"regexp"
	"strconv"
	"strings"
)

type device struct{ ID, Model, Status string }

func devices(s string) []device {
	var out []device
	for _, l := range strings.Split(s, "\n") {
		fields := strings.Fields(l)
		if len(fields) < 2 {
			continue
		}
		id, status := fields[0], fields[1]
		if status != "device" && status != "offline" && status != "unauthorized" {
			continue
		}
		if id == "" || strings.HasPrefix(id, "-") {
			continue
		}
		model := "Android"
		for _, f := range fields[2:] {
			if strings.HasPrefix(f, "model:") {
				model = strings.TrimPrefix(f, "model:")
				if strings.HasPrefix(model, "SM_") {
					model = "SM-" + model[3:]
				} else {
					model = strings.ReplaceAll(model, "_", " ")
				}
			}
		}
		out = append(out, device{id, model, status})
	}
	return out
}

var curRE = regexp.MustCompile(`\bcur=(\d+)x(\d+)`)

// landscape reads the current orientation from "dumpsys window displays".
func landscape(s string) (bool, bool) {
	p, ok := screenSize(s)
	return p.X > p.Y, ok
}

var mainRE = regexp.MustCompile(`mDisplayId=0\b`)

// screenSize reads the size of the main display as it is rotated now. While mirroring runs, the
// list also has the virtual display of scrcpy, which is smaller and often comes first.
func screenSize(s string) (point32, bool) {
	if i := mainRE.FindStringIndex(s); i != nil {
		s = s[i[1]:]
	}
	a := curRE.FindStringSubmatch(s)
	if a == nil {
		return point32{}, false
	}
	w, _ := strconv.Atoi(a[1])
	h, _ := strconv.Atoi(a[2])
	return point32{int32(w), int32(h)}, w >= 16 && h >= 16 && w <= 32000 && h <= 32000
}

// refused reports whether "cmd game" output describes a failure.
func refused(out string) bool {
	s := strings.ToLower(out)
	for _, k := range []string{"not supported", "error:", "invalid ", "unknown command", "failed to", "not of game type"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}
