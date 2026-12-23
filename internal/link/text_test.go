package link

import (
	"strings"
	"testing"
)

func TestATASCII(t *testing.T) {
	for in, want := range map[string]string{
		"caf\u00e9 na\u00efve \u017d\u0161": "cafe naive Zs",
		"\u201chi\u201d \u2014 it\u2019s":   `"hi" -- it's`,
		"done \U0001F389!":                  "done !",
		"\u65e5\u672c":                      "??",
		"a{b}~`c`":                          "a(b)-'c'",
		"x\x1b[31m\x07":                     "x[31m",
	} {
		if got := ATASCII(in); got != want {
			t.Errorf("ATASCII(%q) = %q, want %q", in, got, want)
		}
	}
	for r := rune(1); r < 0x3000; r++ {
		for _, c := range ATASCII(string(r)) {
			if c != '\n' && !printable(c) {
				t.Fatalf("%U became unprintable %U", r, c)
			}
		}
	}
}

func TestLatinTable(t *testing.T) {
	for r, want := range map[rune]string{'\u00c0': "A", '\u00ff': "y", '\u0100': "A",
		'\u0141': "L", '\u0142': "l", '\u0152': "?", '\u017e': "z", '\u017f': "s", '\u0159': "r"} {
		if got := ATASCII(string(r)); got != want {
			t.Errorf("%c = %q, want %q", r, got, want)
		}
	}
}

func TestWrap(t *testing.T) {
	got := Wrap("## Plan\n\n\nI will build **Pong** with a `ball`.\n- first point that is long enough to wrap around\n```\nx\n```\n\n", 20)
	want := []string{"Plan", "", "I will build Pong", "with a ball.", "- first point that",
		"  is long enough to", "  wrap around", "x"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got %q", got)
	}
	long := strings.Repeat("ab", 50)
	if got := Wrap("see "+long, 38); strings.ReplaceAll(strings.Join(got, ""), " ", "") != "see"+long {
		t.Fatalf("long word lost text: %q", got)
	}
}

func FuzzWrap(f *testing.F) {
	f.Add("a b\n  * c", 38)
	f.Fuzz(func(t *testing.T, s string, width int) {
		if width < 4 || width > 60 {
			return
		}
		for _, l := range Wrap(s, width) {
			if len(l) > width {
				t.Fatalf("line %q longer than %d", l, width)
			}
		}
	})
}
