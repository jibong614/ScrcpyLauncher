package main

import "testing"

func TestSwitchLayout(t *testing.T) {
	old, eval := cfg, evalPage
	defer func() { cfg, evalPage = old, eval }()
	script := ""
	evalPage = func(s string) { script = s }
	cfg = baseConfig()
	cfg.Layouts = []Layout{{Name: "가", Map: defaults()}}
	if switchLayout(); script != "" || state.Note != "저장된 배치가 하나뿐입니다." {
		t.Fatal(script, state.Note)
	}
	cfg.Layouts = append(cfg.Layouts, Layout{Name: "나", Map: defaults()})
	if switchLayout(); script != "cycleLayout(1)" || state.Note != "키 배치 • 나" {
		t.Fatal(script, state.Note)
	}
}
