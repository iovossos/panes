//go:build windows

package main

// Updates come from two places: the newest release on GitHub, and a newer PanesSetup.exe where the setup was first
// run from. The window offers what it finds; nothing is replaced until the user presses the button.

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const version = "1.3.0" // keep in step with app.rc and the release tag

var latestURL = "https://api.github.com/repos/iovossos/panes/releases/latest"

func sourceFile() string { return filepath.Join(filepath.Dir(statePath()), "source.txt") }

// fileVersion reads the version stamped into a program, or "" if there is none.
func fileVersion(path string) string {
	n, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || n == 0 {
		return ""
	}
	b := make([]byte, n)
	if windows.GetFileVersionInfo(path, 0, n, unsafe.Pointer(&b[0])) != nil {
		return ""
	}
	var f *windows.VS_FIXEDFILEINFO
	l := uint32(0)
	if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\`, unsafe.Pointer(&f), &l) != nil || f == nil {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", f.FileVersionMS>>16, f.FileVersionMS&0xffff, f.FileVersionLS>>16)
}

func newer(a, b string) bool {
	var x, y [3]int
	if n, _ := fmt.Sscanf(a, "%d.%d.%d", &x[0], &x[1], &x[2]); n != 3 {
		return false
	}
	fmt.Sscanf(b, "%d.%d.%d", &y[0], &y[1], &y[2])
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

type updater struct {
	mu   sync.Mutex
	file string // the setup that will be used
}

func source() string { b, _ := os.ReadFile(sourceFile()); return string(b) }

func (u *updater) watch(found func(string)) {
	best := version
	offer := func(file string) {
		u.mu.Lock()
		defer u.mu.Unlock()
		if v := fileVersion(file); newer(v, best) {
			best, u.file = v, file
			found(v)
		}
	}
	go func() {
		for ; ; time.Sleep(30 * time.Minute) {
			if f, err := download(); err == nil && f != "" {
				offer(f)
			} else if err != nil {
				log.Print("update check: ", err)
			}
		}
	}()
	var size int64
	var mod time.Time
	for ; ; time.Sleep(15 * time.Second) {
		st, err := os.Stat(source())
		if err != nil {
			continue
		}
		if st.Size() != size || !st.ModTime().Equal(mod) { // just changed: let it settle for one round
			size, mod = st.Size(), st.ModTime()
			if time.Since(mod) < time.Minute {
				continue
			}
		}
		offer(source())
	}
}

// download fetches the newest release if it is newer than this program, and checks it against GitHub's checksum.
func download() (string, error) {
	c := http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != via[0].URL.Scheme || len(via) > 5 {
			return errors.New("unexpected redirect")
		}
		return nil
	}}
	get := func(url string, limit int64) ([]byte, error) {
		q, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, err
		}
		q.Header.Set("User-Agent", "Panes/"+version)
		r, err := c.Do(q)
		if err != nil {
			return nil, err
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			return nil, fmt.Errorf("GitHub answered %s", r.Status)
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
		if err == nil && int64(len(b)) > limit {
			err = errors.New("the file is too large")
		}
		return b, err
	}
	b, err := get(latestURL, 1<<20)
	if err != nil {
		return "", err
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(b, &rel); err != nil {
		return "", err
	}
	want := strings.TrimPrefix(rel.Tag, "v")
	if !newer(want, version) {
		return "", nil
	}
	for _, a := range rel.Assets {
		if a.Name != "PanesSetup.exe" {
			continue
		}
		sum, ok := strings.CutPrefix(a.Digest, "sha256:")
		if !ok {
			return "", errors.New("the release has no checksum")
		}
		b, err := get(a.URL, 100<<20)
		if err != nil {
			return "", err
		}
		if fmt.Sprintf("%x", sha256.Sum256(b)) != strings.ToLower(sum) {
			return "", errors.New("the download does not match its checksum")
		}
		d := filepath.Join(filepath.Dir(statePath()), "update")
		os.MkdirAll(d, 0o755)
		f := filepath.Join(d, "PanesSetup.exe")
		if err := os.WriteFile(f+".part", b, 0o755); err != nil {
			return "", err
		}
		if err := os.Rename(f+".part", f); err != nil {
			return "", err
		}
		if v := fileVersion(f); v != want {
			os.Remove(f)
			return "", fmt.Errorf("release %s contains version %q", want, v)
		}
		return f, nil
	}
	return "", errors.New("the release has no PanesSetup.exe")
}

func (u *updater) apply() (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.file == "" || !newer(fileVersion(u.file), version) {
		return "", errors.New("The update is no longer there")
	}
	return installFrom(u.file)
}
