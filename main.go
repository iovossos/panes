//go:build windows

// Panes: several PowerShell windows side by side, with a folder explorer that starts scripts in them.
// The page talks to this program directly inside the window; there is no web server and no open port.
package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	webview2 "github.com/jchv/go-webview2"
)

//go:embed ui
var ui embed.FS

func page() string {
	f := func(n string) string { b, _ := ui.ReadFile("ui/" + n); return string(b) }
	return strings.NewReplacer("/*XTERM_CSS*/", f("xterm.css"), "/*XTERM_JS*/", f("xterm.js"), "/*FIT_JS*/", f("addon-fit.js")).Replace(f("index.html"))
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--selftest" {
		selftest()
		return
	}
	if e, _ := os.Executable(); len(os.Args) > 1 && (os.Args[1] == "--install" || os.Args[1] == "--uninstall") || len(os.Args) == 1 && strings.Contains(strings.ToLower(filepath.Base(e)), "setup") {
		setup(len(os.Args) > 1 && os.Args[1] == "--uninstall", len(os.Args) > 2 && os.Args[2] == "--quiet")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--mcp" {
		mcpMain()
		return
	}
	if f, err := os.OpenFile(filepath.Join(filepath.Dir(statePath()), "log.txt"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		log.SetOutput(f) // why the window could not start, if it could not
	}
	if e, err := os.Executable(); err == nil {
		cleanOld(e) // left over from an update
	}
	g := &manager{m: map[string]*session{}}
	w := webview2.NewWithOptions(webview2.WebViewOptions{AutoFocus: true, DataPath: filepath.Join(filepath.Dir(statePath()), "webview"),
		WindowOptions: webview2.WindowOptions{Title: "Panes", Width: 1500, Height: 900, Center: true, IconId: 32512}})
	if w == nil {
		box(0, "Panes needs the Microsoft Edge WebView2 Runtime, which could not be started.\n\nIt is a free download from Microsoft: search for \"WebView2 Runtime\", install it, and open Panes again.", 0x10)
		return
	}
	hwnd := uintptr(w.Window())
	w.SetSize(720, 460, webview2.HintMin)
	dressWindow(hwnd)
	var upd updater
	w.Bind("apiInfo", func() (string, error) {
		resume := []string{}
		if len(os.Args) > 2 && os.Args[1] == "--resume" {
			resume = strings.FieldsFunc(os.Args[2], func(r rune) bool { return r == ',' })
		}
		b, _ := json.Marshal(map[string]any{"version": version, "build": winBuild(), "resume": resume})
		go upd.watch(func(v string) {
			q, _ := json.Marshal(v)
			w.Dispatch(func() { w.Eval("updateReady(" + string(q) + ")") })
		})
		return string(b), nil
	})
	w.Bind("apiUpdate", func(resume string) error {
		exe, err := upd.apply()
		if err != nil {
			return err
		}
		go func() { // off the window thread: closing consoles can take a moment
			g.stopAll()
			exec.Command(exe, "--resume", resume).Start()
			w.Terminate()
		}()
		return nil
	})
	w.Bind("apiStart", func(id, dir, script string, c, r int) error { return g.start(id, dir, script, c, r) })
	w.Bind("apiWrite", func(id, d string) error { g.write(id, d); return nil })
	w.Bind("apiResize", func(id string, c, r int) error { g.resize(id, c, r); return nil })
	w.Bind("apiStop", func(id string) error { go g.release(id)(); return nil }) // closing can take a moment
	w.Bind("apiDetails", func(id string) (*details, error) { return g.details(id), nil })
	w.Bind("apiList", list)
	w.Bind("apiUp", func(d string) (string, error) { return up(d), nil })
	w.Bind("apiFirst", func() (string, error) { return firstFolder(), nil })
	w.Bind("apiOpen", openOutside)
	w.Bind("apiSave", saveState)
	w.Bind("apiLoad", func() (string, error) { return loadState(), nil })
	w.Bind("apiGetClip", getClip)
	w.Bind("apiSetClip", setClip)
	br := &bridge{wait: map[int]chan string{}}
	br.send = func(js string) { w.Dispatch(func() { w.Eval(js) }) }
	br.log.show = func(e record) {
		b, _ := json.Marshal(e)
		br.send("activity(" + string(b) + ")")
	}
	w.Bind("apiAccess", func(level string, changed bool) error {
		br.setAccess(level)
		if serving.Load() { // a second window does not serve agents, so its setting has no effect
			k := "open"
			if changed {
				k = "access"
			}
			go br.log.write(record{Kind: k, Access: level})
		}
		return nil
	})
	w.Bind("apiLog", func() (string, error) { return recent(), nil })
	w.Bind("apiLogFolder", func() error {
		os.MkdirAll(trailDir(), 0o700)
		return exec.Command("explorer.exe", trailDir()).Start()
	})
	w.Bind("apiReply", func(id int, answer string) error { br.reply(id, answer); return nil })
	w.Bind("apiConnect", connectClaude)
	go servePipe(func(r request, pid uint32) response { return br.serve(g, r, pid) })
	askBeforeClose(hwnd, func() bool {
		n := g.running()
		if n == 0 {
			return true
		}
		s := "1 pane is still running."
		if n > 1 {
			s = fmt.Sprintf("%d panes are still running.", n)
		}
		return box(hwnd, s+"\n\nClosing Panes stops everything in them. Close anyway?", 0x4|0x30|0x100) == 6
	})
	w.SetHtml(page())
	quit := make(chan struct{})
	go func() {
		for {
			select {
			case <-quit:
				return
			case <-time.After(16 * time.Millisecond):
			}
			if out := g.take(); len(out) > 0 {
				b, _ := json.Marshal(out)
				ack := make(chan struct{})
				w.Dispatch(func() { w.Eval("output(" + string(b) + ")"); close(ack) })
				select {
				case <-ack:
				case <-quit:
					return
				}
			}
		}
	}()
	w.Run()
	close(quit)
	g.stopAll()
}
