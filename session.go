//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/UserExistsError/conpty"
)

// session is one real console (ConPTY) with a shell in it.
type session struct {
	id   string
	at   time.Time
	pty  *conpty.ConPty
	mu   sync.Mutex
	buf  []byte
	log  []byte // the last part of the output, for the MCP side
	done bool   // process has ended
	told bool   // the page knows
	once sync.Once
}

type manager struct {
	mu sync.Mutex
	m  map[string]*session
}

// quote makes a PowerShell literal; PowerShell also treats curly quotes as quotes.
func quote(s string) string {
	for _, q := range []string{"'", "\u2018", "\u2019", "\u201a", "\u201b"} {
		s = strings.ReplaceAll(s, q, q+q)
	}
	return "'" + s + "'"
}

func runnable(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".bat", ".cmd", ".ps1", ".py", ".exe":
		return true
	}
	return false
}

func commandLine(script string) string {
	if os.Getenv("PANES_SHELL") == "cmd-real" { // the self-test on Windows
		if script == "" {
			return "cmd.exe"
		}
		return `cmd.exe /k "` + script + `"`
	}
	if os.Getenv("PANES_SHELL") == "cmd" { // the self-test under Wine
		if script == "" {
			return `cmd.exe /c "cmd.exe <CON >CON 2>&1"`
		}
		return `cmd.exe /c "cmd.exe /k "` + script + `" <CON >CON 2>&1"`
	}
	c := "powershell.exe -NoLogo"
	if script != "" {
		run := "& " + quote(script)
		if strings.EqualFold(filepath.Ext(script), ".py") {
			run = "& python " + quote(script)
		}
		c += ` -NoExit -Command "` + run + `"`
	}
	return c
}

func (g *manager) start(id, dir, script string, cols, rows int) error {
	if script != "" {
		if st, err := os.Stat(script); err != nil || st.IsDir() || !runnable(script) {
			return errors.New("Cannot run " + script)
		}
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return errors.New("Folder not found: " + dir)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if s := g.m[id]; s != nil {
		return errors.New("This pane is already running")
	}
	p, err := conpty.Start(commandLine(script), conpty.ConPtyDimensions(size(cols), size(rows)), conpty.ConPtyWorkDir(dir))
	if err != nil {
		return err
	}
	s := &session{id: id, at: time.Now(), pty: p}
	g.m[id] = s
	go func() {
		b := make([]byte, 32<<10)
		for {
			n, err := p.Read(b)
			for n > 0 {
				s.mu.Lock()
				if len(s.buf) < 1<<20 { // the page is behind: let the program wait, as a real console does
					s.buf = append(s.buf, b[:n]...)
					s.log = append(s.log, b[:n]...)
					if len(s.log) > 512<<10 {
						s.log = append([]byte(nil), s.log[len(s.log)-256<<10:]...)
					}
					n = 0
				}
				s.mu.Unlock()
				if n > 0 {
					time.Sleep(10 * time.Millisecond)
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		p.Wait(context.Background())
		time.Sleep(150 * time.Millisecond) // last output
		s.mu.Lock()
		s.done = true
		s.mu.Unlock()
	}()
	return nil
}

func size(n int) int { return min(max(n, 2), 1000) }

func (g *manager) get(id string) *session { g.mu.Lock(); defer g.mu.Unlock(); return g.m[id] }

func (g *manager) write(id, data string) {
	if s := g.get(id); s != nil {
		s.pty.Write([]byte(data))
	}
}

func (g *manager) resize(id string, cols, rows int) {
	if s := g.get(id); s != nil {
		s.pty.Resize(size(cols), size(rows))
	}
}

// stop closes the console, which ends the shell and everything started in it.
func (g *manager) stop(id string) { g.release(id)() }

// release frees the id at once, so that a restart can use it again; the returned function closes the console.
func (g *manager) release(id string) func() {
	g.mu.Lock()
	s := g.m[id]
	delete(g.m, id)
	g.mu.Unlock()
	return func() {
		if s != nil {
			s.once.Do(func() { s.pty.Close() })
		}
	}
}

type details struct {
	PID     int      `json:"pid"`
	Started int64    `json:"started"` // milliseconds
	Inside  []string `json:"inside"`  // programs that run in the pane, the shell itself left out
}

func (g *manager) details(id string) *details {
	s := g.get(id)
	if s == nil {
		return nil
	}
	return &details{PID: s.pty.Pid(), Started: s.at.UnixMilli(), Inside: inside(uint32(s.pty.Pid()))}
}

func (g *manager) running() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, s := range g.m {
		s.mu.Lock()
		if !s.done {
			n++
		}
		s.mu.Unlock()
	}
	return n
}

func (g *manager) stopAll() {
	g.mu.Lock()
	ids := []string{}
	for id := range g.m {
		ids = append(ids, id)
	}
	g.mu.Unlock()
	var w sync.WaitGroup
	for _, id := range ids {
		w.Add(1)
		go func(id string) { defer w.Done(); g.stop(id) }(id)
	}
	ok := make(chan struct{})
	go func() { w.Wait(); close(ok) }()
	select {
	case <-ok:
	case <-time.After(6 * time.Second):
	}
}

type chunk struct {
	ID   string `json:"id"`
	Data []byte `json:"d,omitempty"`
	End  bool   `json:"end,omitempty"`
}

// take collects what every console printed since the last call.
func (g *manager) take() (out []chunk) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for id, s := range g.m {
		s.mu.Lock()
		n := min(len(s.buf), 256<<10)
		if n > 0 {
			out = append(out, chunk{ID: id, Data: append([]byte(nil), s.buf[:n]...)})
			s.buf = append(s.buf[:0], s.buf[n:]...)
		}
		if s.done && !s.told && len(s.buf) == 0 {
			s.told = true
			out = append(out, chunk{ID: id, End: true})
		}
		s.mu.Unlock()
	}
	return
}
