//go:build windows

package main

// The activity log: which agents connected and what they asked for. Every request is written down before it is carried
// out, and nothing is carried out if it cannot be written down. One JSON object per line, one file per month, in the
// "activity" folder next to the saved layout. While Panes serves agents it holds the file so that no other program can
// change or delete it. Nothing here is ever sent anywhere.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// client is what an agent says about itself; app is what Windows says started it.
type client struct {
	Name    string `json:"name,omitempty"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version,omitempty"`
}

type agent struct {
	Label   string `json:"label"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	App     string `json:"app,omitempty"`
	PID     uint32 `json:"pid,omitempty"`
}

type record struct {
	Time   string         `json:"time"`
	Kind   string         `json:"kind"` // connect, disconnect, call, done, access, open
	ID     int64          `json:"id,omitempty"`
	Agent  *agent         `json:"agent,omitempty"`
	Tool   string         `json:"tool,omitempty"`
	Args   map[string]any `json:"args,omitempty"`
	Pane   string         `json:"pane,omitempty"`
	Result string         `json:"result,omitempty"` // ok, failed, refused
	Error  string         `json:"error,omitempty"`
	MS     int64          `json:"ms,omitempty"`
	Access string         `json:"access,omitempty"`
}

type trail struct {
	mu     sync.Mutex
	f      *os.File
	month  string
	n      int64
	agents map[uint32]*agent
	show   func(record) // tells the page
}

func trailDir() string { return filepath.Join(filepath.Dir(statePath()), "activity") }

// open takes the file for this month; others may read it but not write, rename or delete it.
func (t *trail) open(month string) error {
	if t.f != nil && t.month == month {
		return nil
	}
	if err := os.MkdirAll(trailDir(), 0o700); err != nil {
		return err
	}
	name := filepath.Join(trailDir(), month+".jsonl")
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var h windows.Handle
	for i := 0; i < 20; i++ { // a window that is just closing may still hold it
		h, err = windows.CreateFile(p, windows.FILE_APPEND_DATA|windows.SYNCHRONIZE, windows.FILE_SHARE_READ, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err != windows.ERROR_SHARING_VIOLATION {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	if t.f != nil {
		t.f.Close()
	}
	t.f, t.month = os.NewFile(uintptr(h), name), month
	if b := tail(name, 1); len(b) == 1 && b[0] != '\n' { // cut off by a power loss
		t.f.Write([]byte("\n"))
	}
	return nil
}

func (t *trail) write(e record) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	e.Time = now.Format("2006-01-02T15:04:05.000Z07:00")
	if err := t.open(now.Format("2006-01")); err != nil {
		return err
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if n, err := t.f.Write(append(b, '\n')); err != nil || n != len(b)+1 {
		return errors.Join(err, errors.New("the line was not written completely"))
	}
	if t.show != nil {
		t.show(e)
	}
	return nil
}

func (t *trail) next() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.n = max(t.n+1, time.Now().UnixMilli()*1000)
	return t.n
}

// tidy shortens text that comes from an agent and removes characters that could disguise it.
func tidy(s string, n int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r >= 0x7f && r < 0xa0 || r >= 0x200b && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2060 && r <= 0x2069 {
			return -1
		}
		return r
	}, s))
	if q := []rune(s); len(q) > n {
		return string(q[:n]) + "…"
	}
	return s
}

// clip keeps what was asked for as it was, except for very long text.
func clip(args map[string]any) map[string]any {
	o := map[string]any{}
	for k, v := range args {
		if s, ok := v.(string); ok {
			if q := []rune(s); len(q) > 20000 {
				v = fmt.Sprintf("%s… (%d characters in total)", string(q[:20000]), len(q))
			}
		}
		o[k] = v
	}
	if b, err := json.Marshal(o); err != nil || len(b) > 200<<10 {
		return map[string]any{"note": fmt.Sprintf("too large to record, %d bytes", len(b))}
	}
	return o
}

// who finds out which agent is on the other end, and notes when it is new and when it leaves.
func (t *trail) who(pid uint32, c client) (agent, error) {
	t.mu.Lock()
	a, known := t.agents[pid]
	if !known {
		a = &agent{PID: pid, App: startedBy(pid)}
		if t.agents == nil {
			t.agents = map[uint32]*agent{}
		}
		t.agents[pid] = a
	}
	if a.Name == "" {
		a.Name, a.Version = tidy(c.Name, 60), tidy(c.Version, 30)
		a.Label = tidy(c.Title, 60)
		if a.Label == "" {
			a.Label = a.Name
		}
		if a.Label == "claude-ai" {
			a.Label = "Claude"
		}
		if a.Label == "" {
			a.Label = strings.TrimSuffix(filepath.Base("x/"+filepath.ToSlash(a.App)), ".exe")
		}
		if a.App == "" && a.Name == "" {
			a.Label = "Unknown agent"
		}
	}
	v := *a
	t.mu.Unlock()
	if known {
		return v, nil
	}
	if err := t.write(record{Kind: "connect", Agent: &v}); err != nil {
		t.mu.Lock()
		delete(t.agents, pid)
		t.mu.Unlock()
		return v, err
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	go func() {
		if err == nil {
			windows.WaitForSingleObject(h, windows.INFINITE)
			windows.CloseHandle(h)
		}
		t.mu.Lock()
		v := *t.agents[pid]
		delete(t.agents, pid)
		t.mu.Unlock()
		t.write(record{Kind: "disconnect", Agent: &v})
	}()
	return v, nil
}

// startedBy names the program behind a connection: for our own helper that is the program that started it.
func startedBy(pid uint32) string {
	path, born := process(pid)
	me, _ := process(windows.GetCurrentProcessId())
	if !strings.EqualFold(filepath.Dir(path), filepath.Dir(me)) || !strings.HasPrefix(strings.ToLower(filepath.Base(path)), "panes") {
		return path
	}
	s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(s)
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(s, &e); err == nil; err = windows.Process32Next(s, &e) {
		if e.ProcessID == pid {
			if p, b := process(e.ParentProcessID); p != "" && b <= born { // a later process may have got the number of one that ended
				return p
			}
			return ""
		}
	}
	return ""
}

// inside names the programs started by a process, and by those in turn.
func inside(pid uint32) []string {
	out := []string{}
	s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(s)
	kids := map[uint32][]windows.ProcessEntry32{}
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(s, &e); err == nil; err = windows.Process32Next(s, &e) {
		kids[e.ParentProcessID] = append(kids[e.ParentProcessID], e)
	}
	seen := map[uint32]bool{pid: true}
	for todo := []uint32{pid}; len(todo) > 0 && len(out) < 20; todo = todo[1:] {
		_, born := process(todo[0])
		for _, k := range kids[todo[0]] {
			if _, b := process(k.ProcessID); seen[k.ProcessID] || b < born { // a number used again by Windows is no child
				continue
			}
			seen[k.ProcessID] = true
			todo = append(todo, k.ProcessID)
			if n := windows.UTF16ToString(k.ExeFile[:]); !strings.EqualFold(n, "conhost.exe") {
				out = append(out, n)
			}
		}
	}
	return out
}

func process(pid uint32) (path string, born int64) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", 0
	}
	defer windows.CloseHandle(h)
	b, n := make([]uint16, 1024), uint32(1024)
	if windows.QueryFullProcessImageName(h, 0, &b[0], &n) != nil {
		return "", 0
	}
	var c, x, k, u windows.Filetime
	windows.GetProcessTimes(h, &c, &x, &k, &u)
	return windows.UTF16ToString(b[:n]), c.Nanoseconds()
}

func tail(name string, n int64) []byte {
	f, err := os.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > n {
		f.Seek(-n, io.SeekEnd)
	}
	b, _ := io.ReadAll(io.LimitReader(f, n))
	return b
}

// recent gives the page the latest entries, oldest first, as a JSON list.
func recent() string {
	m, _ := filepath.Glob(filepath.Join(trailDir(), "*.jsonl")) // sorted by month
	out := [][]byte{}
	for _, f := range m[max(0, len(m)-2):] {
		for _, l := range bytes.Split(tail(f, 2<<20), []byte("\n")) {
			if json.Valid(l) {
				out = append(out, l)
			}
		}
	}
	return "[" + string(bytes.Join(out[max(0, len(out)-2000):], []byte(","))) + "]"
}
