package main

import (
	"errors"
	"testing"
)

func TestWifiAddr(t *testing.T) {
	for in, want := range map[string]string{" 192.168.0.10 ": "192.168.0.10:5555", "192.168.0.10:37123": "192.168.0.10:37123", "phone.local:5555": "phone.local:5555"} {
		if v, e := wifiAddr(in, "5555"); e != nil || v != want {
			t.Fatal(in, v, e)
		}
	}
	for _, in := range []string{"", "-s:5555", "1.2.3.4:0", "1.2.3.4:70000", "1.2.3.4:abc", "a b:5555", "1.2.3.4:5555:1"} {
		if v, e := wifiAddr(in, "5555"); e == nil {
			t.Fatal(in, v)
		}
	}
	if _, e := wifiAddr("192.168.0.10", ""); e == nil {
		t.Fatal("port must be mandatory")
	}
}
func TestWifiIP(t *testing.T) {
	s := "1: lo    inet 127.0.0.1/8 scope host lo\n14: rmnet0    inet 10.3.2.1/30 scope global rmnet0\n30: wlan0    inet 192.168.0.23/24 brd 192.168.0.255 scope global wlan0\n"
	if v := wifiIP(s); v != "192.168.0.23" {
		t.Fatal(v)
	}
	if v := wifiIP("14: rmnet0    inet 10.3.2.1/30 scope global rmnet0\n"); v != "" {
		t.Fatal("mobile data", v)
	}
}
func TestConnectResult(t *testing.T) {
	for _, s := range []string{"connected to 1.2.3.4:5555", "already connected to 1.2.3.4:5555"} {
		if e := connectResult(s, nil); e != nil {
			t.Fatal(s, e)
		}
	}
	for _, s := range []string{"failed to connect to 1.2.3.4:5555", "cannot connect to 1.2.3.4:5555: refused (10061)", "failed to authenticate to 1.2.3.4:5555", ""} {
		if connectResult(s, nil) == nil {
			t.Fatal(s)
		}
	}
	if connectResult("", errors.New("exit status 1")) == nil {
		t.Fatal("exit status")
	}
}
