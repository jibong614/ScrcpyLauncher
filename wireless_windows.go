package main

import (
	"errors"
	"strings"
	"time"
)

// noTarget drops the device selection for commands handled by the adb server.
func noTarget(c Config) Config {
	c.Serial = ""
	c.Route = "auto"
	return c
}

func wifiTask(c Config, op string, x wireless) (string, error) {
	mu.Lock()
	running := run != nil
	mu.Unlock()
	if running {
		return "", errors.New("미러링을 먼저 종료하세요.")
	}
	if _, e := path(c); e != nil {
		return "", e
	}
	switch op {
	case "wifiusb":
		addr, e := wifiFromUSB(c, x.USB)
		if e != nil {
			return "", e
		}
		pickWireless(addr)
		return "무선으로 연결했습니다. USB 케이블을 빼고 휴대폰 연결을 누르세요. (" + addr + ")", nil
	case "wifioff":
		addr, e := wifiAddr(x.Addr, "5555")
		if e != nil {
			return "", e
		}
		if _, e = adbText(noTarget(c), "disconnect", addr); e != nil {
			return "", errors.New("연결된 무선 기기가 아닙니다. (" + addr + ")")
		}
		return "무선 연결을 해제했습니다.", nil
	case "wifipair":
		addr, e := wifiAddr(x.Pair, "")
		if e != nil {
			return "", e
		}
		code := strings.TrimSpace(x.Code)
		if !codeRE.MatchString(code) {
			return "", errors.New("페어링 코드 6자리를 입력하세요.")
		}
		out, e := adbText(noTarget(c), "pair", addr, code)
		if e != nil || !strings.Contains(strings.ToLower(out), "successfully paired") {
			return "", errors.New("페어링 실패 • 휴대폰의 페어링 창을 열어 둔 채 주소와 코드를 다시 확인하세요.")
		}
		return "페어링했습니다. 이제 무선 디버깅 화면의 'IP 주소 및 포트'를 위 칸에 넣고 휴대폰 연결을 누르세요.", nil
	}
	return "", errors.New("지원하지 않는 작업")
}

// pickWireless hands the address to the page, which owns the saved config.
func pickWireless(addr string) {
	mu.Lock()
	state.Wireless = addr
	mu.Unlock()
}

// wifiConnect also replaces a stale entry that adb still lists as connected.
func wifiConnect(c Config, addr string) error {
	server, target := noTarget(c), noTarget(c)
	target.Serial = addr
	for i := 0; i < 2; i++ {
		if e := connectResult(adbText(server, "connect", addr)); e != nil {
			return e
		}
		if s, e := adb(target, "get-state"); e == nil && strings.TrimSpace(s) == "device" {
			return nil
		}
		if i == 0 {
			adb(server, "disconnect", addr)
		}
	}
	return errors.New("휴대폰이 응답하지 않습니다. 화면을 켜고 디버깅 허용 창을 확인한 뒤 다시 연결하세요.")
}

func wifiFromUSB(c Config, serial string) (string, error) {
	usb := c
	usb.Route = "usb"
	usb.Serial = serial
	if !usb.valid() || isWifi(serial) {
		return "", errors.New("유선 USB에서 기기를 다시 선택하세요.")
	}
	id, e := adb(usb, "get-serialno")
	if e != nil && strings.Contains(e.Error(), "more than one") {
		return "", errors.New("USB 휴대폰이 여러 대입니다. 유선 USB에서 기기를 먼저 선택하세요.")
	}
	usb.Serial = strings.TrimSpace(id)
	if e != nil || usb.Serial == "" || usb.Serial == "unknown" || !usb.valid() {
		return "", errors.New("USB로 연결된 휴대폰을 찾지 못했습니다. 케이블과 디버깅 승인을 확인하세요.")
	}
	out, e := adb(usb, "shell", "ip", "-4", "-o", "addr", "show")
	if e != nil {
		return "", e
	}
	ip := wifiIP(out)
	if ip == "" {
		return "", errors.New("휴대폰의 Wi-Fi 주소를 찾지 못했습니다. PC와 같은 Wi-Fi에 연결하세요.")
	}
	if _, e = adbText(usb, "tcpip", "5555"); e != nil {
		return "", e
	}
	// adbd restarts here, so the first attempts may be refused.
	addr := ip + ":5555"
	limit := time.Now().Add(12 * time.Second)
	for {
		time.Sleep(time.Second)
		if e = wifiConnect(c, addr); e == nil || time.Now().After(limit) {
			return addr, e
		}
	}
}
