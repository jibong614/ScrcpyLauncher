package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, v := range [][2]string{{"1.4.1", "1.4.0"}, {"1.10.0", "1.9.9"}, {"2.0.0", "1.99.99"}} {
		if !newer(v[0], v[1]) || newer(v[1], v[0]) || newer(v[0], v[0]) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"", "1.5", "1.5.0-beta", "x.9.9", "1.5.0.1", "-9.0.0"} {
		if newer(v, "1.4.0") {
			t.Fatal(v)
		}
	}
}
func TestParseRelease(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	good := `{"tag_name":"v1.5.0","draft":false,"prerelease":false,"assets":[{"name":"NOTICE.txt","size":3},{"name":"ScrcpyLauncher.exe","size":9,"digest":"sha256:` + sum + `","browser_download_url":"https://github.com/jibong614/scrcpylauncher/releases/download/v1.5.0/ScrcpyLauncher.exe"}]}`
	if r, ok := parseRelease([]byte(good), "1.4.0"); !ok || r.Version != "1.5.0" || r.Sum != sum || r.Size != 9 {
		t.Fatal(r, ok)
	}
	if _, ok := parseRelease([]byte(good), "1.5.0"); ok {
		t.Fatal("same version")
	}
	for _, v := range [][2]string{{`"draft":false`, `"draft":true`}, {`"prerelease":false`, `"prerelease":true`}, {"sha256:", "md5:"}, {sum, "12"}, {"https://github.com/jibong614/", "https://example.com/"}, {"ScrcpyLauncher.exe\",\"size", "Other.exe\",\"size"}, {`"size":9`, `"size":0`}, {"{", "["}} {
		bad := strings.Replace(good, v[0], v[1], 1)
		if _, ok := parseRelease([]byte(bad), "1.4.0"); bad == good || ok {
			t.Fatal(v)
		}
	}
}
func TestDownloadAndSwap(t *testing.T) {
	body := strings.Repeat("new version ", 50000)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ok" {
			w.WriteHeader(404)
		}
		fmt.Fprint(w, body)
	}))
	defer s.Close()
	d := t.TempDir()
	exe, fresh := filepath.Join(d, "a.exe"), filepath.Join(d, "a.exe.new")
	os.WriteFile(exe, []byte("old"), 0700)
	good := release{URL: s.URL + "/ok", Size: int64(len(body)), Sum: fmt.Sprintf("%x", sha256.Sum256([]byte(body)))}
	short, long, wrong, gone := good, good, good, good
	short.Size--
	long.Size++
	wrong.Sum = strings.Repeat("0", 64)
	gone.URL = s.URL + "/gone"
	for i, v := range []release{short, long, wrong, gone} {
		if download(v, fresh, func(int) {}) == nil {
			t.Fatal("accepted", i)
		}
		if _, e := os.Stat(fresh); e == nil {
			t.Fatal("left a broken file", i)
		}
	}
	last := 0
	if e := download(good, fresh, func(n int) { last = n }); e != nil || last != 100 {
		t.Fatal(e, last)
	}
	if e := swap(exe, fresh); e != nil {
		t.Fatal(e)
	}
	a, _ := os.ReadFile(exe)
	b, _ := os.ReadFile(exe + ".old")
	if string(a) != body || string(b) != "old" {
		t.Fatal("swap")
	}
	// A failed swap puts the running file back.
	if swap(exe, filepath.Join(d, "missing")) == nil {
		t.Fatal("missing file accepted")
	}
	if a, _ = os.ReadFile(exe); string(a) != body {
		t.Fatal("not restored")
	}
}
func TestFinishUpdateArgs(t *testing.T) {
	for _, a := range [][]string{{"x"}, {"x", "-updated"}, {"x", "a", "1"}} {
		if finishUpdate(a) {
			t.Fatal(a)
		}
	}
}

// An agent keeps the program of the last update running; the next update must work all the same.
func TestSwapWhileOldRuns(t *testing.T) {
	d := t.TempDir()
	exe, fresh := filepath.Join(d, "a.exe"), filepath.Join(d, "a.exe.new")
	b, e := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	if e != nil {
		t.Skip(e)
	}
	os.WriteFile(exe+".old", b, 0700)
	os.WriteFile(exe, []byte("now"), 0700)
	os.WriteFile(fresh, []byte("next"), 0700)
	c := exec.Command(exe+".old", "/k")
	in, _ := c.StdinPipe()
	if e = c.Start(); e != nil {
		t.Skip(e)
	}
	defer func() { in.Close(); c.Wait() }()
	if os.Remove(exe+".old") == nil {
		t.Fatal("not in use")
	}
	if e = swap(exe, fresh); e != nil {
		t.Fatal(e)
	}
	if b, _ = os.ReadFile(exe); string(b) != "next" {
		t.Fatal(string(b))
	}
}
