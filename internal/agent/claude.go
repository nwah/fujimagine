package agent

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// Claude is Claude Code.
type Claude struct{}

func (Claude) Name() string { return "claude" }

// Args confines the agent: shell commands run in the sandbox with no network,
// and with dontAsk the file tools are refused anything outside the folder.
func (Claude) Args(t Turn) ([]string, error) {
	allow := []string{"Read(./**)", "Edit(./**)", "Skill"}
	deny := []string{"WebFetch", "WebSearch"}
	permissions := map[string]any{"blockReadsOutsideWorkingDirectories": true}
	settings := map[string]any{
		"disableAllHooks":  true,
		"claudeMdExcludes": outerInstructions(t.Dir),
		"permissions":      permissions,
	}
	args := []string{"claude", "-p", "--output-format", "stream-json", "--verbose",
		"--permission-mode", "dontAsk", "--setting-sources", "project", "--strict-mcp-config"}
	if t.NoShell {
		allow = append(allow, "mcp__fujimagine")
		deny = append(deny, "Bash", "PowerShell")
		// Reading there is allowed by this, writing is not.
		permissions["additionalDirectories"] = append([]string{}, t.Readable...)
		servers, err := json.Marshal(map[string]any{"mcpServers": map[string]any{
			"fujimagine": map[string]any{"command": t.Commands[0], "args": t.Commands[1:]}}})
		if err != nil {
			return nil, err
		}
		args = append(args, "--tools", "Read,Edit,Write,Glob,Grep,Skill", "--mcp-config", string(servers))
	} else {
		settings["sandbox"] = map[string]any{
			"enabled":                  true,
			"failIfUnavailable":        true,
			"autoAllowBashIfSandboxed": true,
			"allowUnsandboxedCommands": false,
			"filesystem":               map[string]any{"allowRead": append([]string{}, t.Readable...)},
		}
	}
	permissions["allow"], permissions["deny"] = allow, deny
	text, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	args = append(args, "--settings", string(text))
	if t.Model != "" {
		args = append(args, "--model", t.Model)
	}
	if t.Session != "" {
		args = append(args, "--resume", t.Session)
	}
	return args, nil
}

// outerInstructions lists the instruction files above dir. They are written for
// other work, often with tools this agent does not have.
func outerInstructions(dir string) []string {
	var out []string
	for parent := filepath.Dir(dir); ; parent = filepath.Dir(parent) {
		for _, name := range []string{"CLAUDE.md", "CLAUDE.local.md", "AGENTS.md", ".claude/**"} {
			out = append(out, filepath.ToSlash(filepath.Join(parent, name)))
		}
		if parent == filepath.Dir(parent) {
			return out
		}
	}
}

func (Claude) Parse(line []byte) []Event {
	var m struct {
		Type, Subtype string
		SessionID     string `json:"session_id"`
		IsError       bool   `json:"is_error"`
		Result        string
		Errors        []string
		Parent        string `json:"parent_tool_use_id"`
		Message       struct {
			Content json.RawMessage
		}
	}
	if json.Unmarshal(line, &m) != nil {
		return nil
	}
	switch m.Type {
	case "system":
		if m.Subtype == "init" {
			return []Event{{Session, m.SessionID}}
		}
	case "result":
		if m.IsError || m.Subtype != "success" {
			why := m.Result
			if why == "" && len(m.Errors) > 0 {
				why = m.Errors[0]
			}
			if why == "" {
				why = "Claude stopped: " + m.Subtype
			}
			return []Event{{Failure, why}}
		}
	case "assistant":
		var parts []struct {
			Type, Text, Name string
			Input            struct {
				Command, Description string
				Path                 string `json:"file_path"`
			}
		}
		if json.Unmarshal(m.Message.Content, &parts) != nil {
			return nil
		}
		var out []Event
		for _, p := range parts {
			ev := Event{Kind: Activity}
			switch {
			case p.Type == "text" && m.Parent == "":
				ev = Event{Text, p.Text}
			case p.Type != "tool_use":
			case p.Name == "Bash":
				ev.Text = describe(p.Input.Command, p.Input.Description)
			case p.Name == "Write" || p.Name == "Edit":
				ev.Text = "Editing " + filepath.Base(p.Input.Path)
			case p.Name == "Read":
				ev.Text = "Reading " + filepath.Base(p.Input.Path)
			case p.Name == "Glob" || p.Name == "Grep":
				ev.Text = "Reading"
			case p.Name == "Skill":
				ev.Text = "Reading the guides"
			case strings.HasPrefix(p.Name, "mcp__fujimagine__"):
				ev.Text = describe("fujimagine "+strings.TrimPrefix(p.Name, "mcp__fujimagine__"), "")
			}
			if ev.Text != "" {
				out = append(out, ev)
			}
		}
		return out
	}
	return nil
}
