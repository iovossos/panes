//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestTools(t *testing.T) {
	var out bytes.Buffer
	mcpServe(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":"x","method":"tools/call","params":{"name":"read_pane","arguments":{"pane":"9"}}}
{"jsonrpc":"2.0","id":4,"method":"what"}
`), &out, func(r request) response {
		if r.Tool == "hello" {
			return response{}
		}
		return response{Error: r.Tool + r.Args["pane"].(string)}
	})
	l := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(l) != 4 {
		t.Fatal(out.String())
	}
	for _, x := range l {
		if !json.Valid([]byte(x)) {
			t.Fatal(x)
		}
	}
	s := out.String()
	for _, w := range []string{`"protocolVersion":"2025-03-26"`, `"type_in_pane"`, `read_pane9`, `"isError":true`, `-32601`} {
		if !strings.Contains(s, w) {
			t.Error("missing", w)
		}
	}
}

func TestPlain(t *testing.T) {
	if g := plain([]byte("\x1b[2J\x1b[H\x1b]0;title\x07\x1b[32mhi\x1b[0m\x1b[5Cthere\r\n10%\r20%\r\nγειά\r\n\r\n\r\nend\r\n"), 9); g != "hi there\n20%\nγειά\n\nend" {
		t.Fatalf("%q", g)
	}
}
