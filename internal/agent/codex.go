package agent

import (
	"encoding/json"
	"path/filepath"
	"regexp"
)

// Codex is OpenAI's Codex CLI.
type Codex struct{}

func (Codex) Name() string { return "codex" }

// Args sets the sandbox with -c because "exec resume" has no option for it.
func (Codex) Args(t Turn) ([]string, error) {
	args := []string{"codex", "exec"}
	if t.Session != "" {
		args = append(args, "resume")
	}
	args = append(args, "--json", "--skip-git-repo-check",
		"-c", `approval_policy="never"`,
		"-c", `sandbox_mode="workspace-write"`,
		"-c", `sandbox_workspace_write.network_access=false`,
		"-c", `sandbox_workspace_write.writable_roots=[]`,
		"-c", `sandbox_workspace_write.exclude_slash_tmp=true`,
		"-c", `sandbox_workspace_write.exclude_tmpdir_env_var=true`,
		"-c", `web_search="disabled"`)
	if t.Model != "" {
		args = append(args, "-m", t.Model)
	}
	if t.Session != "" {
		args = append(args, t.Session)
	}
	return append(args, "-"), nil
}

var shellWrapper = regexp.MustCompile(`^\S*sh -l?c ['"]?`)

func (Codex) Parse(line []byte) []Event {
	var m struct {
		Type     string
		ThreadID string `json:"thread_id"`
		Message  string
		Error    struct{ Message string }
		Item     struct {
			Type, Text, Command string
			Changes             []struct{ Path string }
		}
	}
	if json.Unmarshal(line, &m) != nil {
		return nil
	}
	activity := ""
	switch m.Type + " " + m.Item.Type {
	case "thread.started ":
		return []Event{{Session, m.ThreadID}}
	case "turn.failed ":
		return []Event{{Failure, m.Error.Message}}
	case "item.completed agent_message":
		return []Event{{Text, m.Item.Text}}
	case "item.started command_execution":
		activity = describe(shellWrapper.ReplaceAllString(m.Item.Command, ""), "")
	case "item.started file_change":
		if len(m.Item.Changes) > 0 {
			activity = "Editing " + filepath.Base(m.Item.Changes[0].Path)
		}
	}
	if activity == "" {
		return nil
	}
	return []Event{{Activity, activity}}
}
