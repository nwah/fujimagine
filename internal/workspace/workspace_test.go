package workspace_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"fujimagine"
	"fujimagine/internal/project"
	"fujimagine/internal/workspace"
)

func TestStarterAppBuilds(t *testing.T) {
	dir := t.TempDir()
	w := &workspace.Workspace{Files: fujimagine.Files, References: []string{"/some/folder"}}
	if err := w.Prepare(dir, true); err != nil {
		t.Fatal(err)
	}
	guide, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil || !strings.Contains(string(guide), "/some/folder") {
		t.Fatalf("AGENTS.md: %v", err)
	}

	// What an agent leaves behind must not configure its next turn.
	outside := filepath.Join(t.TempDir(), "keep")
	for _, f := range []string{outside, filepath.Join(dir, ".mcp.json"), filepath.Join(dir, ".claude/settings.json")} {
		if err := os.WriteFile(f, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Skip(err)
	}
	if err := w.Prepare(dir, true); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{".mcp.json", ".claude/settings.json"} {
		if _, err := os.Lstat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("%s survived", gone)
		}
	}
	if data, _ := os.ReadFile(outside); string(data) != "{}" {
		t.Error("a link was followed out of the folder")
	}

	for _, tool := range []string{"make", "cl65", "dir2atr", "atr"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	cmd := exec.Command("make", "atari")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "http_proxy=http://127.0.0.1:1", "https_proxy=http://127.0.0.1:1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make: %v\n%s", err, out)
	}
	for _, f := range []string{"app.com", "app.atr"} {
		data, err := os.ReadFile(filepath.Join(dir, "r2r/atari", f))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := project.Check(data); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
