//go:build windows

package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// PANES_NEXT is a setup with a higher version, stamped 9.9.9.
func TestGitHubUpdate(t *testing.T) {
	next := os.Getenv("PANES_NEXT")
	if next == "" {
		t.Skip("PANES_NEXT not set")
	}
	os.Setenv("LOCALAPPDATA", t.TempDir())
	os.Setenv("APPDATA", t.TempDir())
	exe, err := os.ReadFile(next)
	if err != nil {
		t.Fatal(err)
	}
	tag, digest, name := "v9.9.9", fmt.Sprintf("sha256:%x", sha256.Sum256(exe)), "PanesSetup.exe"
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/file" {
			w.Write(exe)
			return
		}
		fmt.Fprintf(w, `{"tag_name":%q,"assets":[{"name":"notes.txt"},{"name":%q,"browser_download_url":"%s/file","digest":%q}]}`, tag, name, s.URL, digest)
	}))
	defer s.Close()
	latestURL = s.URL
	bad := func(what, want string) {
		if f, err := download(); f != "" || err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal(what, f, err)
		}
	}
	good := digest
	digest = "sha256:" + strings.Repeat("0", 64)
	bad("wrong checksum", "checksum")
	digest = ""
	bad("no checksum", "checksum")
	digest, tag = good, "v9.9.8"
	bad("wrong version inside", "contains version")
	tag, name = "v9.9.9", "other.exe"
	bad("no setup", "no PanesSetup.exe")
	name, tag = "PanesSetup.exe", "v"+version
	if f, err := download(); f != "" || err != nil {
		t.Fatal("same version", f, err)
	}
	tag = "v9.9.9"
	u, got := &updater{}, make(chan string, 1)
	if _, err := u.apply(); err == nil {
		t.Fatal("applied without an offer")
	}
	go u.watch(func(v string) { got <- v })
	if v := <-got; v != "9.9.9" {
		t.Fatal(v)
	}
	// two earlier copies still run and cannot be deleted; the update must work all the same
	inst := filepath.Join(installDir(), "Panes.exe")
	os.MkdirAll(installDir(), 0o755)
	for _, n := range []string{inst, inst + ".old"} {
		os.WriteFile(n, exe, 0o755)
		c := exec.Command(n, "--mcp")
		in, _ := c.StdinPipe()
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		defer c.Wait()
		defer in.Close()
	}
	if runtime.GOOS == "windows" && os.Remove(inst+".old") == nil {
		t.Log("this system lets a running program be deleted")
	}
	p, err := u.apply()
	if err != nil || fileVersion(p) != "9.9.9" || source() != "" {
		t.Fatal(p, err, fileVersion(p), source())
	}
}
