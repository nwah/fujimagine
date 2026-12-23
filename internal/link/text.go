// Package link speaks the Atari link protocol of docs/protocol.md.
package link

import (
	"strings"
	"unicode"
)

// Widths of the frontend's text areas.
const (
	LineWidth   = 38
	StatusWidth = 38
)

var replacements = map[rune]string{
	'\u2018': "'", '\u2019': "'", '\u201C': `"`, '\u201D': `"`, '`': "'",
	'\u2013': "-", '\u2014': "--", '\u2212': "-", '\u2011': "-",
	'\u2026': "...", '\u2022': "*", '\u00B7': "*", '\u00D7': "x",
	'\u2192': "->", '\u2190': "<-", '\u2713': "OK", '\u2714': "OK", '\u2705': "OK",
	'\u00DF': "ss", '\u00E6': "ae", '\u00C6': "AE", '\u00F8': "o", '\u00D8': "O",
	'{': "(", '}': ")", '~': "-", '\t': "  ", '\u00A0': " ",
}

// Base letters of Latin-1 and Latin Extended-A, in code point order from
// U+00C0; '.' marks the ones without one.
const latin = "AAAAAA.CEEEEIIIIDNOOOOO..UUUUY..aaaaaa.ceeeeiiiidnooooo..uuuuy.y" +
	"AaAaAaCcCcCcCcDdDdEeEeEeEeEeGgGgGgGgHhHhIiIiIiIiIi..JjKk.LlLlLlLlLlNnNnNn..." +
	"OoOoOo..RrRrRrSsSsSsSsTtTtTtUuUuUuUuUuUuWwYyYZzZzZzs"

// ATASCII converts text to the characters the frontend can show, which are the
// same codes in ASCII. Newlines are kept.
func ATASCII(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch rep, ok := replacements[r]; {
		case ok:
			b.WriteString(rep)
		case r == '\n' || printable(r):
			b.WriteRune(r)
		case r >= 0xC0 && int(r-0xC0) < len(latin) && latin[r-0xC0] != '.':
			b.WriteByte(latin[r-0xC0])
		case r < 0x20 || unicode.In(r, unicode.Mn, unicode.Cf, unicode.So, unicode.Sk):
			// Controls, combining marks and emoji only add noise.
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

func printable(r rune) bool {
	return r >= 0x20 && r <= 0x5F || r >= 'a' && r <= 'z' || r == '|'
}

// Line converts s to one line of at most width characters.
func Line(s string, width int) string {
	s = strings.Join(strings.Fields(ATASCII(s)), " ")
	if len(s) > width {
		return strings.TrimRight(s[:width-2], " ") + ".."
	}
	return s
}

// Wrap converts s and breaks it into lines of at most width characters. Runs of
// blank lines become one; the light Markdown agents write is taken out.
func Wrap(s string, width int) []string {
	var out []string
	for _, para := range strings.Split(ATASCII(plain(s)), "\n") {
		para = strings.TrimRight(para, " ")
		body := strings.TrimLeft(para, " ")
		indent := min(len(para)-len(body), width/2)
		if body == "" {
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			continue
		}
		hang := indent
		if strings.HasPrefix(body, "* ") || strings.HasPrefix(body, "- ") {
			hang += 2
		}
		line := strings.Repeat(" ", indent)
		empty := true
		for _, word := range strings.Fields(body) {
			if !empty && len(line)+1+len(word) > width {
				out = append(out, line)
				line, empty = strings.Repeat(" ", hang), true
			}
			if !empty {
				line += " "
			}
			for len(line)+len(word) > width { // longer than a line by itself
				n := width - len(line)
				out = append(out, line+word[:n])
				word, line = word[n:], strings.Repeat(" ", hang)
			}
			line += word
			empty = false
		}
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// plain strips Markdown emphasis, code marks, headings and fences.
func plain(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	out := lines[:0]
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") {
			continue
		}
		if h := strings.TrimLeft(t, "#"); h != t && strings.HasPrefix(h, " ") {
			l = strings.TrimSpace(h)
		}
		l = strings.ReplaceAll(l, "**", "")
		l = strings.ReplaceAll(l, "`", "")
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}
