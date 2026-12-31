package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Variables, so that a test build can point them at a local server.
var releaseAPI = "https://api.github.com/repos/jibong614/scrcpylauncher/releases/latest"
var releaseFiles = "https://github.com/jibong614/"

const releasePage = "https://github.com/jibong614/scrcpylauncher/releases/latest"
const releaseName = "ScrcpyLauncher.exe"

// release is a newer version that can be installed.
type release struct {
	Version, URL, Sum string
	Size              int64
}

var latest release

// newer compares versions such as 1.10.0 number by number. Anything else is not a release.
func newer(a, b string) bool {
	x, ok := numbers(a)
	y, fine := numbers(b)
	return ok && fine && slices.Compare(x, y) > 0
}
func numbers(s string) ([]uint64, bool) {
	var v []uint64
	for _, p := range strings.Split(s, ".") {
		n, e := strconv.ParseUint(p, 10, 31)
		if e != nil {
			return nil, false
		}
		v = append(v, n)
	}
	return v, len(v) == 3
}

// parseRelease reports a release only when it is newer than now and its file can be verified.
func parseRelease(b []byte, now string) (release, bool) {
	var v struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct {
			Name, Digest string
			Size         int64
			URL          string `json:"browser_download_url"`
		}
	}
	if json.Unmarshal(b, &v) != nil || v.Draft || v.Prerelease {
		return release{}, false
	}
	r := release{Version: strings.TrimPrefix(v.Tag, "v")}
	if !newer(r.Version, now) {
		return release{}, false
	}
	for _, a := range v.Assets {
		sum, ok := strings.CutPrefix(strings.ToLower(a.Digest), "sha256:")
		if a.Name == releaseName && ok && len(sum) == 64 && a.Size > 0 && a.Size < 200<<20 && strings.HasPrefix(a.URL, releaseFiles) {
			r.URL, r.Sum, r.Size = a.URL, sum, a.Size
			return r, true
		}
	}
	return release{}, false
}

func fetch(url string, limit time.Duration) (*http.Response, error) {
	q, e := http.NewRequest("GET", url, nil)
	if e != nil {
		return nil, e
	}
	q.Header.Set("User-Agent", "ScrcpyLauncher")
	r, e := (&http.Client{Timeout: limit}).Do(q)
	if e == nil && r.StatusCode != http.StatusOK {
		r.Body.Close()
		e = errors.New(r.Status)
	}
	return r, e
}

// checkUpdate stays silent on failure: the launcher must work without a network.
func checkUpdate() {
	r, e := fetch(releaseAPI, 15*time.Second)
	if e != nil {
		return
	}
	defer r.Body.Close()
	b, e := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if e != nil {
		return
	}
	if v, ok := parseRelease(b, version); ok {
		mu.Lock()
		latest = v
		state.Newer = v.Version
		mu.Unlock()
	}
}

// download writes the file to p and keeps it only when size and checksum match.
func download(v release, p string, progress func(int)) error {
	r, e := fetch(v.URL, 10*time.Minute)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	f, e := os.Create(p)
	if e != nil {
		return e
	}
	h := sha256.New()
	var n int64
	buf := make([]byte, 128<<10)
	for {
		k, re := r.Body.Read(buf)
		if k > 0 {
			if n += int64(k); n > v.Size {
				e = errors.New("파일 크기가 다릅니다.")
				break
			}
			h.Write(buf[:k])
			if _, e = f.Write(buf[:k]); e != nil {
				break
			}
			progress(int(n * 100 / v.Size))
		}
		if re == io.EOF {
			break
		}
		if e = re; e != nil {
			break
		}
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e == nil && (n != v.Size || hex.EncodeToString(h.Sum(nil)) != v.Sum) {
		e = errors.New("받은 파일이 원본과 다릅니다.")
	}
	if e != nil {
		os.Remove(p)
	}
	return e
}

// swap puts fresh in place of exe. Windows lets a running exe be renamed, not overwritten.
// The previous file stays as .old until the new version runs.
func swap(exe, fresh string) error {
	// An AI agent may still be running the .old file of the update before. It cannot be
	// replaced then, only moved aside.
	if e := os.Remove(exe + ".old"); e != nil && !os.IsNotExist(e) {
		os.Rename(exe+".old", exe+".old"+strconv.FormatInt(time.Now().UnixNano(), 36))
	}
	if e := os.Rename(exe, exe+".old"); e != nil {
		return e
	}
	if e := os.Rename(fresh, exe); e != nil {
		return errors.Join(e, os.Rename(exe+".old", exe))
	}
	return nil
}

func applyUpdate(v release, progress func(int)) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	fresh := exe + ".new"
	if e = download(v, fresh, progress); e != nil {
		return fmt.Errorf("새 버전을 받지 못했습니다. 잠시 뒤 다시 시도하세요. • %w", e)
	}
	if e = swap(exe, fresh); e != nil {
		os.Remove(fresh)
		return fmt.Errorf("파일을 바꾸지 못했습니다. 다운로드 페이지에서 직접 받아 덮어쓰세요. • %w", e)
	}
	cmd := exec.Command(exe, "-updated", strconv.Itoa(os.Getpid()))
	cmd.Dir = filepath.Dir(exe)
	if e = cmd.Start(); e != nil {
		os.Remove(exe)
		return fmt.Errorf("새 버전을 열지 못해 원래 버전으로 되돌렸습니다. • %w", errors.Join(e, os.Rename(exe+".old", exe)))
	}
	cmd.Process.Release()
	return nil
}

// finishUpdate runs in the new version: it waits for the old one to close and removes its file.
func finishUpdate(args []string) bool {
	if len(args) != 3 || args[1] != "-updated" {
		return false
	}
	if pid, e := strconv.Atoi(args[2]); e == nil && pid > 0 {
		if p, e := os.FindProcess(pid); e == nil {
			done := make(chan struct{})
			go func() { p.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
			}
		}
	}
	if exe, e := os.Executable(); e == nil {
		go func() {
			for range 20 {
				left := false
				files, _ := os.ReadDir(filepath.Dir(exe))
				for _, f := range files {
					if strings.HasPrefix(f.Name(), filepath.Base(exe)+".old") {
						left = os.Remove(filepath.Join(filepath.Dir(exe), f.Name())) != nil || left
					}
				}
				if !left {
					return
				}
				time.Sleep(500 * time.Millisecond)
			}
		}()
	}
	return true
}
