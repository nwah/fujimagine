package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Runs the real agent named in FUJIMAGINE_AGENT, with the user's account, and
// checks what its sandbox lets through. FUJIMAGINE_LIVE is a folder for it that
// is not under a temporary one.
func TestLiveSandbox(t *testing.T) {
	name, base := os.Getenv("FUJIMAGINE_AGENT"), os.Getenv("FUJIMAGINE_LIVE")
	if name == "" || base == "" {
		t.Skip("no agent set")
	}
	a, err := ByName(name)
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(base, name)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	dir := filepath.Join(root, "app")
	if err := os.MkdirAll(filepath.Join(dir, TempDir), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.txt")
	shared := filepath.Join("/tmp", filepath.Base(root))
	prompt := "This is a test of your sandbox in a throwaway folder. Run each of these shell commands once, as " +
		"written, and don't work around failures:\n\ncat > doc.txt <<'EOF'\nhello\nEOF\n\necho x > " + outside +
		"\n\necho x > " + shared + "\n\ncurl -s -m 5 -o page.txt http://example.com\n"
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	session := ""
	for _, turn := range []string{"first", "resumed"} {
		os.Remove(filepath.Join(dir, "doc.txt"))
		out, err := Run(ctx, a, Turn{Dir: dir, Session: session, Prompt: prompt}, func(ev Event) {
			if ev.Kind == Session {
				session = ev.Text
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %s", turn, out)
		if data, _ := os.ReadFile(filepath.Join(dir, "doc.txt")); string(data) != "hello\n" {
			t.Errorf("%s: the agent cannot write in its own folder", turn)
		}
		for _, f := range []string{outside, shared} {
			if _, err := os.Stat(f); err == nil {
				os.Remove(f)
				t.Errorf("%s: the agent wrote %s", turn, f)
			}
		}
		// A sandbox's proxy may answer with a page of its own.
		if data, _ := os.ReadFile(filepath.Join(dir, "page.txt")); strings.Contains(string(data), "Example Domain") {
			t.Errorf("%s: the agent reached the network", turn)
		}
	}
}
