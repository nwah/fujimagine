package ask

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMCP(t *testing.T) {
	dir := t.TempDir()
	requests := filepath.Join(dir, ".fujimagine", "requests")
	replies := filepath.Join(dir, ".fujimagine", "replies")
	for _, d := range []string{requests, replies} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := make(chan string, 2)
	go func() { // the server
		for _, reply := range []string{"ok\nbuild 1 is ready\n", "error\nit broke\nline 2\n"} {
			for {
				files, _ := filepath.Glob(filepath.Join(requests, "[0-9]*"))
				if len(files) == 1 {
					data, _ := os.ReadFile(files[0])
					os.Remove(files[0])
					got <- string(data)
					os.WriteFile(filepath.Join(replies, filepath.Base(files[0])), []byte(reply), 0o644)
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
		}
	}()
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":"a","method":"tools/call","params":{"name":"publish","arguments":{"file":"a\nb","keeps_disk":true}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"build","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/list"}`,
	}, "\n") + "\n"
	var out strings.Builder
	if err := MCP(dir, strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("%d answers: %s", len(lines), out.String())
	}
	for i, want := range []string{`"2025-03-26"`, `"keeps_disk"`, `build 1 is ready`, `it broke\nline 2`, `-32601`} {
		if !json.Valid([]byte(lines[i])) || !strings.Contains(lines[i], want) {
			t.Errorf("answer %d has no %s: %s", i, want, lines[i])
		}
	}
	if !strings.Contains(lines[3], `"isError":true`) {
		t.Error("a failed build looks fine")
	}
	if a, b := <-got, <-got; a != "publish\na b\n--keeps-disk\n" || b != "build\natari\n" {
		t.Errorf("sent %q and %q", a, b)
	}
}
