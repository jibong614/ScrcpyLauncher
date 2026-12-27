package main

import (
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// wireless carries the form values that are never stored in Config.
type wireless struct{ Addr, USB, Pair, Code string }

var hostRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)
var codeRE = regexp.MustCompile(`^[0-9]{6}$`)
var inetRE = regexp.MustCompile(`(?m)^\d+:\s+(\S+)\s+inet\s+(\d+\.\d+\.\d+\.\d+)/`)

func isWifi(id string) bool {
	return strings.Contains(id, ":") || strings.Contains(id, "_adb-tls-")
}

// wifiAddr normalizes host:port. An empty port argument makes the port mandatory.
func wifiAddr(s, port string) (string, error) {
	s = strings.TrimSpace(s)
	if port != "" && !strings.Contains(s, ":") {
		s += ":" + port
	}
	host, p, e := net.SplitHostPort(s)
	n, bad := strconv.Atoi(p)
	if e != nil || bad != nil || n < 1 || n > 65535 || !hostRE.MatchString(host) {
		return "", errors.New("주소를 192.168.0.10:5555 형식으로 입력하세요.")
	}
	return net.JoinHostPort(host, strconv.Itoa(n)), nil
}

// wifiIP reads "ip -4 -o addr show". Station Wi-Fi first, then the phone's own hotspot.
func wifiIP(s string) string {
	hits := inetRE.FindAllStringSubmatch(s, -1)
	for _, prefix := range []string{"wlan", "swlan", "ap"} {
		for _, h := range hits {
			if strings.HasPrefix(h[1], prefix) {
				return h[2]
			}
		}
	}
	return ""
}

// connectResult: "adb connect" can exit with 0 even when it fails.
func connectResult(out string, err error) error {
	if err == nil && strings.Contains(strings.ToLower(out), "connected to ") {
		return nil
	}
	s := strings.ToLower(out)
	if err != nil {
		s += strings.ToLower(err.Error())
	}
	if strings.Contains(s, "authenticate") || strings.Contains(s, "unauthorized") {
		return errors.New("휴대폰에 뜬 디버깅 허용 창을 승인한 뒤 다시 연결하세요. 창이 없으면 페어링이 필요합니다.")
	}
	return errors.New("무선 연결 실패 • 같은 Wi-Fi인지, 주소와 포트가 맞는지 확인하세요.")
}
