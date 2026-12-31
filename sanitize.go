package main

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const tabWidth = 4

// isZeroWidthJunk reports invisible characters whose width terminals and
// width-measuring libraries disagree about, which shifts or overlaps text.
func isZeroWidthJunk(r rune) bool {
	switch {
	case r >= 0x200B && r <= 0x200F, // zero-width space/joiners, LRM/RLM
		r >= 0x202A && r <= 0x202E, // bidi embeddings/overrides
		r >= 0x2060 && r <= 0x2064,
		r >= 0x2066 && r <= 0x2069, // bidi isolates
		r == 0xFEFF, r == 0x00AD, r == 0xFFFC, r == 0xFFFD:
		return true
	}
	return false
}

// sanitizeText makes arbitrary clipboard text safe to draw in the TUI.
// It strips escape sequences, converts \r / \r\n to newlines (a bare \r would
// send the cursor back and overprint the line), expands tabs to spaces, and
// drops other control characters. Newlines are preserved.
func sanitizeText(s string) string {
	s = ansi.Strip(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteRune(r)
		case r == '\t':
			b.WriteString(strings.Repeat(" ", tabWidth))
		case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f:
			// drop control characters
		case isZeroWidthJunk(r):
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sanitizeLine is sanitizeText collapsed onto a single line.
func sanitizeLine(s string) string {
	s = sanitizeText(s)
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
}
