package preview

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	got, err := commands([]string{"wait:1", "key:return", "joy:left+fire", "start"})
	want := "FRAME 61,PING,KEY RETURN,FRAME 10,PING,JOY 0 left fire,FRAME 2,PING,CONSOL start,FRAME 10,PING,CONSOL,FRAME 2,PING"
	if err != nil || strings.Join(got, ",") != want {
		t.Errorf("%q %v", got, err)
	}
	for _, bad := range []string{"wait:0", "wait:NaN", "wait:1e9", "key:A\nQUIT", "key:", "joy:left fire", "MEMDUMP x", ""} {
		if _, err := commands([]string{bad}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// Set FUJIMAGINE_EMULATOR to the emulator, FUJIMAGINE_PROGRAM to an XEX and, if
// wanted, FUJIMAGINE_STEPS to preview steps.
func TestEmulator(t *testing.T) {
	emulator, file := os.Getenv("FUJIMAGINE_EMULATOR"), os.Getenv("FUJIMAGINE_PROGRAM")
	if emulator == "" || file == "" {
		t.Skip("no emulator set")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	png, text, err := Run(context.Background(), emulator, data, "xex", strings.Fields(os.Getenv("FUJIMAGINE_STEPS")))
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("%d bytes of picture, %v", len(png), err)
	}
	t.Logf("screen: %q", text)
	if out := os.Getenv("FUJIMAGINE_PNG"); out != "" {
		os.WriteFile(out, png, 0o644)
	}
}
