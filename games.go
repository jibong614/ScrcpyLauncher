package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"
)

type game struct{ ID, Name string }

// packageRE also keeps shell characters out of the adb command line.
var packageRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_]+)+$`)

// parseApps reads "scrcpy --list-apps". System apps are marked with a star. Java pads a name to 30 UTF-16
// units before the package; a longer name leaves the package on the next line.
func parseApps(out string, system bool) []game {
	var list []game
	name := ""
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if name != "" {
			id, long := strings.TrimSpace(line), name
			name = ""
			if strings.HasPrefix(line, "    ") && packageRE.MatchString(id) {
				list = append(list, game{id, long})
				continue
			}
		}
		rest, ok := strings.CutPrefix(line, " - ")
		if !ok && system {
			rest, ok = strings.CutPrefix(line, " * ")
		}
		if !ok {
			continue
		}
		if s := utf16.Encode([]rune(rest)); len(s) > 31 && s[30] == ' ' {
			if id := string(utf16.Decode(s[31:])); packageRE.MatchString(id) {
				list = append(list, game{id, strings.TrimSpace(string(utf16.Decode(s[:30])))})
				continue
			}
		}
		name = strings.TrimSpace(rest)
	}
	return list
}

// modesCommand asks the phone which modes each app has. Only apps of the game category have any.
func modesCommand(apps []game) string {
	ids := make([]string, len(apps))
	for i, a := range apps {
		ids[i] = a.ID
	}
	return "for p in " + strings.Join(ids, " ") + "; do cmd game list-modes $p; done"
}

var modesRE = regexp.MustCompile(`(?m)^(\S+) current mode: .*available game modes: \[([^\]]*)\]`)

// onlyGames returns false when the phone cannot tell games apart (Android 13).
func onlyGames(apps []game, modes string) ([]game, bool) {
	hits := modesRE.FindAllStringSubmatch(modes, -1)
	if len(hits) == 0 {
		return apps, false
	}
	has := map[string]bool{}
	for _, h := range hits {
		has[h[1]] = h[2] != ""
	}
	list := []game{}
	for _, a := range apps {
		if has[a.ID] {
			list = append(list, a)
		}
	}
	return list, true
}

// scaleArg turns 80 into the "0.8" that Android 13 and later accept.
func scaleArg(percent int) string { return fmt.Sprintf("0.%d", percent/10) }

var scalingRE = regexp.MustCompile(`(?:scaling|downscalefactor|scalingfactor)[:=](\d*\.?\d+)`)

// scaleResult reports whether the performance mode has the wanted scaling.
func scaleResult(s string, percent int) bool {
	s = strings.ToLower(strings.ReplaceAll(s, " ", ""))
	if strings.Contains(s, "notsupported") || strings.Contains(s, "nointervention") {
		return false
	}
	// Other modes of the same game may have a scaling of their own.
	if _, mode, ok := strings.Cut(s, "gamemode:2,"); ok {
		s, _, _ = strings.Cut(mode, "gamemode:")
	}
	for _, h := range scalingRE.FindAllStringSubmatch(s, -1) {
		if strings.TrimRight(h[1], "0") == scaleArg(percent) {
			return true
		}
	}
	return false
}
