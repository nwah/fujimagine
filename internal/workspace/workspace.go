// Package workspace prepares the folder an agent works in.
package workspace

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type Workspace struct {
	Files fs.FS
	// References are folders the user lets the agent read for examples.
	References []string
	// CanPreview tells whether the preview command works.
	CanPreview bool
	// Builder is builder.Native if the agent can run make itself.
	Builder string
	// Program is the fujimagine program on Windows, where the agent cannot
	// run the shell script; empty elsewhere.
	Program string
	// NoShell tells whether the agent has tools instead of commands.
	NoShell bool
}

// Prepare fills a new app folder and puts back the parts that belong to the
// server. It runs before every turn, while no agent does: what the agent may
// have left in .claude or .mcp.json would otherwise configure its next run.
//
// helpKey also puts back the HELP key handler, unless the user has a final
// version of the app without it.
func (w *Workspace) Prepare(dir string, helpKey bool) error {
	empty, err := isEmpty(dir)
	if err != nil {
		return err
	}
	if empty {
		for from, to := range map[string]string{
			"template/app":              ".",
			"client/mekkogx":            "mekkogx",
			"client/_cache/fujinet-lib": "_cache/fujinet-lib",
			"client/_cache/atari":       "_cache/atari",
		} {
			if err := w.copyTree(from, filepath.Join(dir, filepath.FromSlash(to))); err != nil {
				return err
			}
		}
	}
	for _, name := range []string{".claude", ".agents", ".codex", ".mcp.json", ".fujimagine",
		"CLAUDE.md", "CLAUDE.local.md", "AGENTS.md", "AGENTS.override.md"} {
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	if helpKey {
		if err := w.addHelpKey(dir); err != nil {
			return err
		}
	}
	for _, to := range []string{".claude/skills", ".agents/skills"} {
		if err := w.copyTree("skills", filepath.Join(dir, filepath.FromSlash(to))); err != nil {
			return err
		}
	}
	if err := w.copyTree("template/meta", filepath.Join(dir, ".fujimagine")); err != nil {
		return err
	}
	for _, d := range []string{"requests", "replies", "tmp"} {
		if err := os.Mkdir(filepath.Join(dir, ".fujimagine", d), 0o755); err != nil {
			return err
		}
	}
	meta := filepath.Join(dir, ".fujimagine")
	if err := os.WriteFile(filepath.Join(meta, "builder"), []byte(w.Builder+"\n"), 0o644); err != nil {
		return err
	}
	if w.Program != "" {
		if err := os.Remove(filepath.Join(meta, "fujimagine")); err != nil {
			return err
		}
		script := "@\"" + w.Program + "\" ask \"%~dp0..\" %*\r\n"
		if err := os.WriteFile(filepath.Join(meta, "fujimagine.cmd"), []byte(script), 0o755); err != nil {
			return err
		}
	}
	guide, err := fs.ReadFile(w.Files, "template/AGENTS.md")
	if err != nil {
		return err
	}
	text := string(guide) + w.extra()
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(text), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("@AGENTS.md\n"), 0o644)
}

// addHelpKey writes through os.Root, because src may be a link of the agent's.
func (w *Workspace) addHelpKey(dir string) error {
	data, err := fs.ReadFile(w.Files, "template/dev/help_key.s")
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	const name = "src/help_key.s"
	if old, err := fs.ReadFile(root.FS(), name); err == nil && string(old) == string(data) {
		return nil // keeps the file's time, so nothing is built again
	}
	root.Remove(name)
	f, err := root.OpenFile(filepath.FromSlash(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil // the agent moved its sources; publishing tells it what is missing
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}

func (w *Workspace) extra() string {
	var b strings.Builder
	if w.NoShell {
		b.WriteString("\n## Commands\n\nYou have no shell here. Where the guides use `.fujimagine/fujimagine`, " +
			"call the tool of the same\nname from the `fujimagine` server instead: build, publish, preview, status, name. " +
			"Work on files with\nyour file tools; there is no `make`, `ls` or `rm`.\n")
	} else if w.Program != "" {
		b.WriteString("\n## Commands\n\nThis is Windows: where the guides use `.fujimagine/fujimagine`, " +
			"run `.fujimagine\\fujimagine.cmd`.\n")
	}
	if !w.CanPreview {
		b.WriteString("\n## Preview\n\nNo emulator is installed on this computer, so `preview` does not work.\n" +
			"Publish once the app compiles and you have read the code through again.\n")
	}
	if len(w.References) > 0 {
		b.WriteString("\n## Reference folders\n\nThe user lets you read these for examples and shared code. " +
			"They are read-only; copy\nwhat you need.")
		if !w.NoShell {
			b.WriteString(" Read them with shell commands (`ls`, `grep -r`, `cat`): file tools may be refused.")
		}
		b.WriteString("\n\n")
		for _, r := range w.References {
			fmt.Fprintf(&b, "- `%s`\n", r)
		}
	}
	return b.String()
}

func isEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	return len(entries) == 0, err
}

func (w *Workspace) copyTree(from, to string) error {
	return fs.WalkDir(w.Files, from, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out := filepath.Join(to, filepath.FromSlash(strings.TrimPrefix(name, from)))
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		data, err := fs.ReadFile(w.Files, name)
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		// embed.FS keeps no modes.
		if strings.HasPrefix(string(data), "#!") || path.Ext(name) == ".sh" {
			mode = 0o755
		}
		return os.WriteFile(out, data, mode)
	})
}
