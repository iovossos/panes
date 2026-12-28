//go:build windows

package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/windows"
)

type entry struct {
	Name string `json:"n"`
	Path string `json:"p"`
	Dir  bool   `json:"d"`
	Run  bool   `json:"r"`
}

func hidden(path string) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return true
	}
	a, err := windows.GetFileAttributes(p)
	return err != nil || a&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM) != 0
}

// list returns a folder's contents, folders first. An empty path lists the drives.
func list(dir string) ([]entry, error) {
	out := []entry{}
	if dir == "" {
		m, err := windows.GetLogicalDrives()
		for i := 0; i < 26; i++ {
			if m&(1<<i) != 0 {
				d := string(rune('A'+i)) + `:\`
				out = append(out, entry{d, d, true, false})
			}
		}
		return out, err
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		p := filepath.Join(dir, e.Name())
		if hidden(p) {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			if st, err := os.Stat(p); err == nil {
				isDir = st.IsDir()
			}
		}
		out = append(out, entry{e.Name(), p, isDir, !isDir && runnable(e.Name())})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func up(dir string) string {
	if p := filepath.Dir(dir); p != dir && dir != "" {
		return p
	}
	return ""
}

func statePath() string {
	d := os.Getenv("LOCALAPPDATA")
	if d == "" {
		d = os.TempDir()
	}
	d = filepath.Join(d, "Panes")
	os.MkdirAll(d, 0o755)
	return filepath.Join(d, "state.json")
}

func saveState(s string) error {
	p := statePath()
	if err := os.WriteFile(p+".new", []byte(s), 0o644); err != nil {
		return err
	}
	return os.Rename(p+".new", p)
}

func loadState() string { b, _ := os.ReadFile(statePath()); return string(b) }

// firstFolder is where the explorer starts the first time: where the setup was run from, or the desktop.
func firstFolder() string {
	if b, err := os.ReadFile(filepath.Join(filepath.Dir(statePath()), "first.txt")); err == nil {
		if st, err := os.Stat(string(b)); err == nil && st.IsDir() {
			return string(b)
		}
	}
	if d, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0); err == nil {
		return d
	}
	h, _ := os.UserHomeDir()
	return h
}

// openOutside opens a file or folder the normal Windows way.
func openOutside(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("open")
	return windows.ShellExecute(0, verb, p, nil, nil, windows.SW_SHOWNORMAL)
}
