package main

import (
	"regexp"
	"strings"
)

var displayRE = regexp.MustCompile(`mDisplayId=\d+`)
var focusRE = regexp.MustCompile(`mFocusedApp=.*? u\d+ ([\w.]+)/`)

// frontApp finds the app in front on the main display in "dumpsys window displays". The virtual
// display of scrcpy is in the same list.
func frontApp(s string) string {
	if i := mainRE.FindStringIndex(s); i != nil {
		s = s[i[1]:]
		if j := displayRE.FindStringIndex(s); j != nil {
			s = s[:j[0]]
		}
	}
	m := focusRE.FindStringSubmatch(s)
	if m == nil || !packageRE.MatchString(m[1]) {
		return ""
	}
	return m[1]
}

// layoutFor returns the layout made for an app, or -1. The one in use wins.
func layoutFor(c Config, app string) int {
	if app == "" {
		return -1
	}
	if c.Layout < len(c.Layouts) && c.Layouts[c.Layout].App == app {
		return c.Layout
	}
	for i, l := range c.Layouts {
		if l.App == app {
			return i
		}
	}
	return -1
}

// follower decides when a new app in front changes the layout. A choice made with F8 stays while
// the same game runs, also after a short look at another app.
type follower struct {
	app  string
	away int // answers in a row without it
}

const awayLimit = 5 // about 10 seconds

func (f *follower) next(c Config, app string) int {
	if app == f.app {
		f.away = 0
		return -1
	}
	if app != "" {
		if f.away++; f.away >= awayLimit {
			f.app = ""
		}
	}
	i := layoutFor(c, app)
	if i < 0 {
		return -1
	}
	*f = follower{app: app}
	if i == c.Layout {
		return -1
	}
	return i
}

func hasApps(c Config) bool {
	for _, l := range c.Layouts {
		if l.App != "" {
			return true
		}
	}
	return false
}

// frontQuery answers every line it reads, so the PC sets the pace and closing its input ends it.
var frontQuery = "while read x; do dumpsys window displays | grep -E 'mDisplayId=|mFocusedApp='; echo " + frontEnd + "; done"

const frontEnd = "=end="

// frontScan is a bufio.SplitFunc for the answers.
func frontScan(b []byte, eof bool) (int, []byte, error) {
	if i := strings.Index(string(b), frontEnd); i >= 0 {
		return i + len(frontEnd), b[:i], nil
	}
	if eof {
		return len(b), nil, nil
	}
	return 0, nil, nil
}
