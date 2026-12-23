// Package ask is the agent's side of the commands the server answers (see
// server/commands.go). On macOS and Linux a shell script does this job. Windows
// has no shell to rely on, and Claude Code no sandbox for one, so there the
// agent uses this instead: from the command line, or as MCP tools.
package ask

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const patience = 6 * time.Minute // longer than a build may take

// Do sends one command from the app folder dir and waits for the answer.
func Do(dir string, args []string) (string, error) {
	meta := filepath.Join(dir, ".fujimagine")
	clean := make([]string, len(args))
	for i, a := range args { // one argument per line
		clean[i] = strings.Join(strings.FieldsFunc(a, func(r rune) bool { return r == '\n' || r == '\r' }), " ")
	}
	id := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	hidden := filepath.Join(meta, "requests", "."+id)
	if err := os.WriteFile(hidden, []byte(strings.Join(clean, "\n")+"\n"), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(hidden, filepath.Join(meta, "requests", id)); err != nil {
		return "", err
	}
	answer := filepath.Join(meta, "replies", id)
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		data, err := os.ReadFile(answer)
		// The answer is complete once its last line ends.
		if err != nil || !strings.HasSuffix(string(data), "\n") {
			continue
		}
		os.Remove(answer)
		result, text, _ := strings.Cut(strings.TrimSuffix(string(data), "\n"), "\n")
		if result != "ok" {
			return "", errors.New(text)
		}
		return text, nil
	}
	return "", errors.New("no answer from the Fujimagine server")
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func schema(required []string, props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

func text(about string) map[string]any { return map[string]any{"type": "string", "description": about} }

var tools = []tool{
	{"build", "Compile the app. Returns the end of the compiler output; all of it is in .fujimagine/build.log.",
		schema([]string{}, map[string]any{"target": text("make target; atari if left out, or clean")})},
	{"publish", "Offer a built program to the user on the Atari.",
		schema([]string{"file"}, map[string]any{"file": text("for example r2r/atari/app.com"),
			"keeps_disk": map[string]any{"type": "boolean", "description": "the app needs its disk while it runs"},
			"no_help":    map[string]any{"type": "boolean", "description": "a final version, asked for by the user, without the HELP key"}})},
	{"preview", "Run a built program in an emulator. Saves a screenshot and returns the screen text.",
		schema([]string{"file"}, map[string]any{"file": text("for example r2r/atari/app.com"),
			"steps": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
				"description": "what to do after it has started, for example wait:1 joy:right start"}})},
	{"plan", "Show the user your plan and wait for approval. End the turn after it.",
		schema([]string{"text"}, map[string]any{"text": text("at most 6 lines of 38 characters, plain ASCII")})},
	{"status", "Show the user one line in the chat right now.",
		schema([]string{"text"}, map[string]any{"text": text("plain ASCII")})},
	{"name", "Set the app's title.",
		schema([]string{"text"}, map[string]any{"text": text("up to 24 characters")})},
}

type call struct {
	Name      string
	Arguments struct {
		Target, File, Text string
		KeepsDisk          bool `json:"keeps_disk"`
		NoHelp             bool `json:"no_help"`
		Steps              []string
	}
}

func (c call) args() []string {
	a := c.Arguments
	switch c.Name {
	case "build":
		if a.Target == "" {
			a.Target = "atari"
		}
		return []string{"build", a.Target}
	case "publish":
		args := []string{"publish", a.File}
		if a.KeepsDisk {
			args = append(args, "--keeps-disk")
		}
		if a.NoHelp {
			args = append(args, "--no-help")
		}
		return args
	case "plan":
		return append([]string{"plan"}, strings.Split(a.Text, "\n")...)
	case "preview":
		return append([]string{"preview", a.File}, a.Steps...)
	}
	return []string{c.Name, a.Text}
}

// MCP serves the commands as tools of a Model Context Protocol server on r and
// w until r ends.
func MCP(dir string, r io.Reader, w io.Writer) error {
	in := bufio.NewReader(r)
	out := json.NewEncoder(w)
	for {
		line, err := in.ReadBytes('\n')
		var m struct {
			ID     json.RawMessage
			Method string
			Params json.RawMessage
		}
		if json.Unmarshal(line, &m) == nil && len(m.ID) > 0 && m.Method != "" {
			reply := map[string]any{"jsonrpc": "2.0", "id": m.ID}
			if result, bad := answer(dir, m.Method, m.Params); bad != "" {
				reply["error"] = map[string]any{"code": -32601, "message": bad}
			} else {
				reply["result"] = result
			}
			if err := out.Encode(reply); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

func answer(dir, method string, params json.RawMessage) (result any, bad string) {
	switch method {
	case "initialize":
		var p struct{ ProtocolVersion string }
		json.Unmarshal(params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		return map[string]any{"protocolVersion": p.ProtocolVersion,
			"capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo":   map[string]any{"name": "fujimagine", "version": "1"}}, ""
	case "ping":
		return map[string]any{}, ""
	case "tools/list":
		return map[string]any{"tools": tools}, ""
	case "tools/call":
		var c call
		err := json.Unmarshal(params, &c)
		said := ""
		if err == nil {
			said, err = Do(dir, c.args())
		}
		if err != nil {
			said = err.Error()
		}
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": said}}, "isError": err != nil}, ""
	}
	return nil, "no method " + method
}
