package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestSanitizeTextRemovesOverprintingControls(t *testing.T) {
	in := "a\tb\rc\x1b[31mred\x1b[0m\x00\u200bz\r\nend"
	got := sanitizeText(in)
	want := "a    b\ncred" + "z\nend"
	if got != want {
		t.Fatalf("sanitizeText = %q, want %q", got, want)
	}
	if strings.ContainsAny(got, "\r\t\x1b\x00") {
		t.Fatalf("control characters survived: %q", got)
	}
}

func TestSanitizeLineIsSingleLine(t *testing.T) {
	got := sanitizeLine("  hello\t\tworld\r\nnext  \n")
	if got != "hello world next" {
		t.Fatalf("sanitizeLine = %q", got)
	}
}

func TestParseLineSanitizesPreview(t *testing.T) {
	e := parseLine("7\tfoo\x1b[1mbar\r\tbaz")
	if strings.ContainsAny(e.Preview, "\r\t\x1b") {
		t.Fatalf("preview not sanitised: %q", e.Preview)
	}
}

func TestListTruncationUsesDisplayWidth(t *testing.T) {
	// 40 CJK glyphs are 80 cells wide; rune-count truncation would overflow.
	s := strings.Repeat("漢", 40)
	out := ansi.Truncate(s, 20, "…")
	if w := ansi.StringWidth(out); w > 20 {
		t.Fatalf("truncated width %d > 20", w)
	}
}
