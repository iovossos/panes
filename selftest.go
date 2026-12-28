//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/UserExistsError/conpty"
	"golang.org/x/sys/windows"
)

// selftest checks everything except the window itself. Prints one line per check.
func selftest() {
	conpty.UnderWine = os.Getenv("PANES_SHELL") == "cmd"
	if len(os.Args) > 2 {
		if f, err := os.Create(os.Args[2]); err == nil {
			os.Stdout = f
		}
	}
	if conpty.UnderWine { // like a program started from the desktop
		for _, h := range []uint32{windows.STD_INPUT_HANDLE, windows.STD_OUTPUT_HANDLE, windows.STD_ERROR_HANDLE} {
			windows.SetStdHandle(h, 0)
		}
	}
	bad := 0
	check := func(name string, ok bool, info ...any) {
		if !ok {
			bad++
		}
		fmt.Println(map[bool]string{true: "ok  ", false: "FAIL"}[ok], name, fmt.Sprint(info...))
	}
	d, _ := os.MkdirTemp("", "panes test's")
	bat := filepath.Join(d, "hello world.bat")
	os.WriteFile(bat, []byte("@echo off\r\necho HELLO-%~n0\r\necho IN %cd%\r\n"), 0o644)
	os.WriteFile(filepath.Join(d, "a.txt"), nil, 0o644)
	os.Mkdir(filepath.Join(d, "zdir"), 0o755)
	es, err := list(d)
	check("list", err == nil && len(es) == 3 && es[0].Dir && es[1].Name == "a.txt" && !es[1].Run && es[2].Run, es)
	dr, _ := list("")
	check("drives", len(dr) > 0, dr)
	check("up", up(`C:\a\b`) == `C:\a` && up(`C:\`) == "" && up("") == "")
	if os.Getenv("PANES_SHELL") == "" {
		check("quote", commandLine(`C:\it's\x.bat`) == `powershell.exe -NoLogo -NoExit -Command "& 'C:\it''s\x.bat'"`, commandLine(`C:\it's\x.bat`))
	}
	me, _ := os.Executable()
	check("own version", fileVersion(me) == version && newer("1.10.0", "1.9.9") && !newer("1.2.0", "1.2.0") && !newer("", "1.2.0") && !newer("1.1.9", "1.2.0"), fileVersion(me))
	check("windows build", winBuild() > 10000, winBuild())
	check("state", saveState(`{"x":1}`) == nil && loadState() == `{"x":1}`)
	os.Remove(statePath())
	check("clipboard", setClip("γειά ✓") == nil && func() bool { s, _ := getClip(); return s == "γειά ✓" }())
	g := &manager{m: map[string]*session{}}
	seen := map[string]string{}
	wait := func(id, want string) bool {
		for i := 0; i < 400; i++ {
			for _, c := range g.take() {
				seen[c.ID] += string(c.Data)
				if c.End {
					seen[c.ID] += "<END>"
				}
			}
			if strings.Contains(seen[id], want) {
				return true
			}
			time.Sleep(25 * time.Millisecond)
		}
		return false
	}
	check("start script", g.start("1", d, bat, 100, 30) == nil && wait("1", "HELLO-hello world"), fmt.Sprintf("%q", seen["1"]))
	check("start shell", g.start("2", d, "", 80, 24) == nil)
	g.write("2", "echo two-%RANDOM%-x & set /a 40+2\r")
	check("typing", wait("2", "42"), fmt.Sprintf("%q", seen["2"]))
	g.resize("2", 120, 40)
	check("refuse", g.start("3", d, filepath.Join(d, "a.txt"), 80, 24) != nil && g.start("1", d, "", 80, 24) != nil && g.start("4", d+"nope", "", 80, 24) != nil)
	check("running", g.running() == 2, g.running())
	// the MCP side, over the real pipe, with a stand-in for the page
	br := &bridge{wait: map[int]chan string{}}
	asked := []string{}
	br.send = func(js string) {
		asked = append(asked, js)
		var id int
		fmt.Sscanf(js, "mcp(%d,", &id)
		if strings.Contains(js, "read_pane") {
			go br.reply(id, "error:no page here")
			return
		}
		go br.reply(id, `{"panes":[{"id":"2","name":"PowerShell"}]}`)
	}
	go servePipe(func(r request) response { return br.handle(g, r) })
	time.Sleep(200 * time.Millisecond)
	r := callPipe(request{Tool: "list_panes"})
	check("mcp off by default", strings.Contains(r.Error, "switched off"), r)
	br.setAccess("read")
	r = callPipe(request{Tool: "list_panes"})
	check("mcp list", r.Error == "" && strings.Contains(r.Text, "PowerShell"), r)
	r = callPipe(request{Tool: "read_pane", Args: map[string]any{"pane": "2", "lines": 5.0}})
	check("mcp read", strings.Contains(r.Text, "42") && !strings.Contains(r.Text, "\x1b"), fmt.Sprintf("%q", r))
	r = callPipe(request{Tool: "type_in_pane", Args: map[string]any{"pane": "2", "text": "echo no"}})
	check("mcp read-only holds", strings.Contains(r.Error, "look but not touch"), r)
	br.setAccess("full")
	r = callPipe(request{Tool: "type_in_pane", Args: map[string]any{"pane": "2", "text": "set /a 70*11"}})
	check("mcp type", r.Error == "" && wait("2", "770"), r)
	r = callPipe(request{Tool: "nonsense"})
	check("mcp unknown", r.Error != "", r)
	g.write("2", "exit\r")
	check("exit noticed", wait("2", "<END>") && g.running() == 1, g.running())
	cfg := filepath.Join(d, "c.json")
	os.WriteFile(cfg, []byte("{\"theme\":\"dark\",\"mcpServers\":{\"other\":{\"command\":\"x\"}}}"), 0o644)
	e1 := addServer(cfg, `C:\P\Panes.exe`)
	b1, _ := os.ReadFile(cfg)
	check("connect keeps settings", e1 == nil && strings.Contains(string(b1), `"theme"`) && strings.Contains(string(b1), `"other"`) && strings.Contains(string(b1), `C:\\P\\Panes.exe`), string(b1))
	os.WriteFile(cfg, []byte("{broken"), 0o644)
	b1, _ = os.ReadFile(cfg)
	check("connect leaves a broken file alone", addServer(cfg, "x") != nil && string(b1) == "{broken")
	t := time.Now()
	g.stopAll()
	check("stop all", g.running() == 0 && time.Since(t) < 5*time.Second, time.Since(t))
	fmt.Println(bad, "problems")
	if bad > 0 {
		os.Exit(1)
	}
}
