package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Layout is a saved key layout. The page keeps the one in use equal to Config.Map.
type Layout struct {
	Name         string
	Map          Mapping
	App, AppName string // the game that brings this layout up by itself
	Shot         string // the picture behind the keys, see shots.go
}
type Config struct {
	Toolbar, Monitor, Overlay                                                                     bool
	Multi                                                                                         bool // several keys at a time, see wire
	Path, Serial, Wifi                                                                            string
	FPS, Size, Rate, Buffer, AudioBuffer                                                          int
	Codec, Decoder, Route, Rotation, Keyboard, Mouse                                              string
	Audio, Off, Awake, Full, Top, Pad, PowerOff, Borderless, Touches, Stats, View, NoClip, NoWake bool
	Wheel, Reverse                                                                                bool
	Step, Clear                                                                                   int
	Record, Retry                                                                                 bool
	Map                                                                                           Mapping
	Bar                                                                                           []int  // toolbar buttons in order; null is the default
	Theme                                                                                         string // dark or light
	Layouts                                                                                       []Layout
	Layout                                                                                        int
	App, AppName                                                                                  string // the game to scale; empty until the user picks one
	Scale                                                                                         int
	AI                                                                                            bool   // AI agents may control the phone, see agent_windows.go
	AIApps                                                                                        []game // but only these apps
}

func baseConfig() Config {
	return Config{Toolbar: true, Monitor: true, Overlay: true, Multi: true, FPS: 60, Size: 1920, Rate: 16, Buffer: 30, Codec: "h264", Decoder: "d3d11va", Route: "usb", Keyboard: "sdk", Mouse: "sdk", Audio: true, Awake: true, Stats: true, Wheel: true, Step: 10, Clear: 35, Scale: 80, Theme: "dark", Map: defaults()}
}
func load(dir string) Config {
	c := baseConfig()
	exe, _ := os.Executable()
	c.Path = filepath.Dir(exe)
	for _, file := range []string{"flip6.json", "flip5.json"} {
		if b, e := os.ReadFile(filepath.Join(dir, file)); e == nil {
			v := baseConfig()
			if json.Unmarshal(b, &v) == nil && v.valid() {
				return v
			}
		}
	}
	var old struct {
		Path    string
		Mapping *Mapping
	}
	if b, e := os.ReadFile(filepath.Join(dir, "settings.json")); e == nil && json.Unmarshal(b, &old) == nil {
		if old.Path != "" {
			c.Path = old.Path
		}
		if old.Mapping != nil {
			c.Map = *old.Mapping
			if !c.valid() {
				c.Map = defaults()
			}
		}
	}
	return c
}
func (m Mapping) valid() bool {
	if m.Radius < 0 || m.Radius > 5 {
		return false
	}
	for i, v := range m.Keys {
		if v < 0 || v >= len(names) || m.Kinds[i] < 0 || m.Kinds[i] >= kinds || m.Args[i] < 0 || m.Args[i] > 400 || len(m.Steps[i]) > maxSteps {
			return false
		}
		if t := m.Tapes[i]; t != nil {
			if _, ok := t.events(); !ok {
				return false
			}
		}
		for _, s := range m.Steps[i] {
			if s.X < 0 || s.X > 1 || s.Y < 0 || s.Y > 1 || s.Wait < 0 || s.Wait > maxWait {
				return false
			}
		}
	}
	return true
}
func (c Config) valid() bool {
	if !c.Map.valid() || !validBar(c.Bar) || c.Theme != "dark" && c.Theme != "light" || c.App != "" && !packageRE.MatchString(c.App) || len([]rune(c.AppName)) > 200 || c.Scale < 50 || c.Scale > 90 || c.Scale%10 != 0 || len(c.Layouts) > 50 || len(c.AIApps) > 100 || c.Layout < 0 || c.Layout > 0 && c.Layout >= len(c.Layouts) || c.Step < 3 || c.Step > 24 || c.Clear < 0 || c.Clear > 80 || c.FPS < 1 || c.FPS > 240 || c.Rate < 1 || c.Rate > 100 || c.Size < 0 || c.Size > 8192 || strings.ContainsAny(c.Serial, " \t\r\n\x00") || strings.HasPrefix(c.Serial, "-") {
		return false
	}
	for _, a := range c.AIApps {
		if !packageRE.MatchString(a.ID) || len([]rune(a.Name)) > 200 {
			return false
		}
	}
	for _, l := range c.Layouts {
		if !l.Map.valid() || len([]rune(l.Name)) > 40 || l.App != "" && !packageRE.MatchString(l.App) || len([]rune(l.AppName)) > 200 || l.Shot != "" && !shotRE.MatchString(l.Shot) {
			return false
		}
	}
	return true
}
func (c Config) selectArgs() []string {
	if c.Serial != "" {
		return []string{"-s", c.Serial}
	}
	switch c.Route {
	case "usb":
		return []string{"-d"}
	case "wifi":
		return []string{"-e"}
	}
	return nil
}

// separate: input goes through its own connection. It needs the picture in its original rotation.
func (c Config) separate() bool { return c.Multi && c.Map.On && !c.View && c.Rotation == "" }

// args builds the scrcpy command line. With hands, the window itself takes no mouse input.
func (c Config) args(hands bool) ([]string, error) {
	if !c.valid() {
		return nil, errors.New("설정값과 시리얼을 확인하세요.")
	}
	a := append(c.selectArgs(), fmt.Sprintf("--max-fps=%d", c.FPS), fmt.Sprintf("--video-bit-rate=%dM", c.Rate), "--video-codec="+c.Codec, "--hwdec="+c.Decoder)
	if c.Size > 0 {
		a = append(a, fmt.Sprintf("--max-size=%d", c.Size))
	}
	if c.Buffer > 0 {
		a = append(a, fmt.Sprintf("--video-buffer=%d", c.Buffer))
	}
	if c.Audio && c.AudioBuffer > 0 {
		a = append(a, fmt.Sprintf("--audio-buffer=%d", c.AudioBuffer))
	}
	if c.Rotation != "" {
		a = append(a, "--orientation="+c.Rotation)
	}
	if !c.View {
		if c.Map.On {
			c.Keyboard = "disabled"
		}
		if c.Map.On || c.Wheel {
			c.Mouse = "sdk"
		}
		if hands {
			c.Mouse = "disabled"
		}
		a = append(a, "--keyboard="+c.Keyboard, "--mouse="+c.Mouse)
		if c.Pad {
			a = append(a, "--gamepad=uhid")
		}
	}
	for _, p := range []struct {
		on   bool
		flag string
	}{{!c.Audio, "no-audio"}, {c.Off && !c.View, "turn-screen-off"}, {c.Awake && !c.View, "stay-awake"}, {c.Awake && !c.View, "keep-active"}, {c.Full, "fullscreen"}, {c.Top, "always-on-top"}, {c.PowerOff && !c.View, "power-off-on-close"}, {c.Borderless, "window-borderless"}, {c.Touches && !c.View, "show-touches"}, {c.Stats, "print-fps"}, {c.View, "no-control"}, {c.NoClip, "no-clipboard-autosync"}, {c.NoWake, "no-power-on"}} {
		if p.on {
			a = append(a, "--"+p.flag)
		}
	}
	return a, nil
}

// tapeArgs builds the command line of a second scrcpy that only writes a video file.
func (c Config) tapeArgs(video string) []string {
	a := append(c.selectArgs(), "--no-window", "--no-playback", "--no-control", fmt.Sprintf("--max-fps=%d", c.FPS), fmt.Sprintf("--video-bit-rate=%dM", c.Rate), "--video-codec="+c.Codec)
	if c.Size > 0 {
		a = append(a, fmt.Sprintf("--max-size=%d", c.Size))
	}
	if !c.Audio {
		a = append(a, "--no-audio")
	}
	return append(a, "--record="+video)
}
func pinch(step, dir, i int) float64 {
	if dir < 0 {
		i = 6 - i
	}
	return .08 + float64(step*i)/600
}
