//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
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
	os.Setenv("LOCALAPPDATA", filepath.Join(d, "own settings")) // away from the real settings and log
	os.MkdirAll(os.Getenv("LOCALAPPDATA"), 0o755)
	bat := filepath.Join(d, "hello world.bat")
	os.WriteFile(bat, []byte("@echo off\r\necho HELLO-%~n0\r\necho IN %cd%\r\n"), 0o644)
	os.WriteFile(filepath.Join(d, "a.txt"), nil, 0o644)
	os.Mkdir(filepath.Join(d, "zdir"), 0o755)
	es, err := list(d)
	check("list", err == nil && len(es) == 4 && es[0].Dir && es[1].Dir && es[2].Name == "a.txt" && !es[2].Run && es[3].Run, es)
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
	i := g.details("2")
	check("details", i != nil && i.PID > 0 && time.Since(time.UnixMilli(i.Started)) < time.Minute && g.details("nope") == nil, fmt.Sprintf("%+v", i))
	g.start("5", d, "", 80, 24)
	shut := g.release("5")
	check("an id can be used again at once", g.start("5", d, "", 80, 24) == nil && g.running() == 3, g.running())
	shut()
	g.write("5", "set /a 50+5\r")
	check("the new pane is unharmed", wait("5", "55"), fmt.Sprintf("%q", seen["5"]))
	g.stop("5")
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
		if strings.Contains(js, `"about"`) {
			go br.reply(id, "PowerShell in test")
			return
		}
		go br.reply(id, `{"panes":[{"id":"2","name":"PowerShell"}]}`)
	}
	go servePipe(func(r request, pid uint32) response { return br.serve(g, r, pid) })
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
	// the activity log: a real second process, as Claude would start it
	child := exec.Command(me, "--mcp")
	in, _ := child.StdinPipe()
	said, _ := child.StdoutPipe()
	child.Start()
	fmt.Fprintln(in, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"robo\u202e","version":"7"}}}`)
	fmt.Fprintln(in, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"type_in_pane","arguments":{"pane":"2","text":"echo audit-me"}}}`)
	in.Close()
	io.ReadAll(said)
	child.Wait()
	time.Sleep(500 * time.Millisecond)
	var rs []record
	json.Unmarshal([]byte(recent()), &rs)
	kinds, last := "", record{}
	for _, x := range rs {
		if x.Agent != nil && x.Agent.Name == "robo" {
			kinds += x.Kind + " "
			if x.Kind == "call" {
				last = x
			}
		}
	}
	check("log of one agent", kinds == "connect call done disconnect ", kinds, len(rs))
	check("log says who and what", last.Args["text"] == "echo audit-me" && last.Pane == "PowerShell in test" && last.Agent.Version == "7" && strings.EqualFold(last.Agent.App, me), fmt.Sprintf("%+v %+v", last, last.Agent))
	refused := 0
	for _, x := range rs {
		if x.Result == "refused" {
			refused++
		}
	}
	check("log keeps refusals", refused == 2, refused)
	name := filepath.Join(trailDir(), time.Now().Format("2006-01")+".jsonl")
	_, e0 := os.OpenFile(name, os.O_WRONLY, 0)
	check("log cannot be changed by others", e0 != nil && os.Remove(name) != nil && os.Rename(name, name+"x") != nil, e0)
	was := len(asked)
	held := br.log.f
	br.log.month, br.log.f = "", nil // cannot be opened again while the first handle holds it
	r = callPipe(request{Tool: "open_pane", Args: map[string]any{"folder": d}})
	check("no log, no action", strings.Contains(r.Error, "nothing was done") && len(asked) == was, r)
	held.Close()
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
