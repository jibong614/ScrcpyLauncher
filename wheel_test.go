package main

import (
	"encoding/binary"
	"os"
	"strings"
	"testing"
)

func mousePacket(kind uint32, flags uint16, delta int16) []byte {
	b := make([]byte, 48)
	binary.LittleEndian.PutUint32(b, kind)
	binary.LittleEndian.PutUint32(b[4:], 48)
	binary.LittleEndian.PutUint16(b[28:], flags)
	binary.LittleEndian.PutUint16(b[30:], uint16(delta))
	return b
}
func TestRawMouseBatch(t *testing.T) {
	var data []byte
	for i := 0; i < 250; i++ {
		data = append(data, mousePacket(0, 0, 0)...)
	}
	if wheelSum(data, 250) != 0 {
		t.Fatal("pointer movement triggered zoom")
	}
	for _, pkt := range [][]byte{mousePacket(0, 0x400, 120), mousePacket(0, 0x800, 120), mousePacket(1, 0x400, 120), mousePacket(0, 0x400, -30)} {
		data = append(data, pkt...)
	}
	if v := wheelSum(data, 254); v != 90 {
		t.Fatal(v)
	}
	if v := wheelSum(data[:len(data)-22], 254); v != 120 {
		t.Fatal("partial", v)
	}
	if wheelSum(make([]byte, 48), 1) != 0 {
		t.Fatal("bad size")
	}
}
func TestWheelSteps(t *testing.T) {
	q, r := steps(0, 90, 30)
	if q != 1 || r != 0 {
		t.Fatal(q, r)
	}
	q, r = steps(0, 0, -240)
	if q != -2 || r != 0 {
		t.Fatal(q, r)
	}
	q, _ = steps(3, 0, 1200)
	if q != 4 {
		t.Fatal("burst")
	}
}
func TestNoMouseHook(t *testing.T) {
	for _, p := range []string{"input_windows.go", "raw_windows.go", "bar_windows.go", "main_windows.go"} {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(string(b), "SetWindowsHookEx") {
			t.Fatal("blocking hook", p)
		}
	}
}
