package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/muesli/reflow/wordwrap"
	"github.com/muesli/reflow/wrap"
)

// renderTextPreview decodes and word-wraps text for the preview pane.
func renderTextPreview(entry ClipEntry, snippets *SnippetStore, width, height int) string {
	data, err := decodeEntry(entry, snippets)
	if err != nil {
		return dimStyle().Render("(decode error)")
	}

	text := sanitizeText(string(data))
	if width < 1 {
		width = 1
	}
	if text == "" {
		return dimStyle().Render("(empty)")
	}

	// Word wrap at boundaries, then hard-break long unbreakable strings
	wrapped := wrap.String(wordwrap.String(text, width), width)

	lines := strings.Split(wrapped, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}

	return fgStyle().Render(strings.Join(lines, "\n"))
}

// showKittyImage writes kitty graphics protocol escape sequences directly
// to /dev/tty, bypassing bubbletea/lipgloss which would corrupt APC sequences.
// Kitty renders images on a separate layer above text, so they persist
// across bubbletea screen redraws.
var lastTmpImage string

var (
	imageGen atomic.Int64 // bumped on every image redraw request
	imageMu  sync.Mutex   // serialises direct /dev/tty image writes
)

const imageDrawDelay = 30 * time.Millisecond

func cleanupTmpImage() {
	if lastTmpImage != "" {
		os.Remove(lastTmpImage)
		lastTmpImage = ""
	}
}

// imagePreviewRect returns the 1-based cell bounding box (col, row, cols, rows)
// for rendering a kitty image without overlapping the search bar, preview
// metadata line, or bottom keybinding hints.
func imagePreviewRect(w, h int, full bool) (col, row, cols, rows int) {
	if full {
		// Top margin on row 1, hint bar on row h, 1-row gap above hints.
		col = 2
		row = 2
		cols = w - 2
		rows = h - 3
	} else {
		// Rows 1..3: search box, row 4: preview metadata label, row h: hints.
		listWidth := w * 50 / 100
		col = listWidth + 3
		cols = w - listWidth - 3
		if h >= 8 {
			row = 6      // 1-row gap below metadata on row 4
			rows = h - 7 // ends at row h-2 (1-row gap above hints on row h)
		} else {
			row = 5
			rows = h - 5 // ends at row h-1 (strictly above hints on row h)
		}
	}
	if cols < 1 || rows < 1 {
		return 0, 0, 0, 0
	}
	return col, row, cols, rows
}

func showKittyImage(entry ClipEntry, snippets *SnippetStore, col, row, cols, rows int) {
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	defer tty.Close()

	data, err := decodeEntry(entry, snippets)
	if err != nil || len(data) == 0 {
		return
	}

	cleanupTmpImage()

	tmp, err := os.CreateTemp("", "yoink-img-*.png")
	if err != nil {
		return
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return
	}
	tmp.Close()
	lastTmpImage = tmp.Name()

	imgW, imgH := parseImageDim(entry.ImageDim)
	fitC, fitR := fitImage(imgW, imgH, cols, rows)

	offsetCol := (cols - fitC) / 2
	offsetRow := (rows - fitR) / 2

	pathB64 := base64.StdEncoding.EncodeToString([]byte(tmp.Name()))

	// Clear all previous images
	fmt.Fprint(tty, "\x1b_Ga=d,d=A\x1b\\")

	// Save cursor, move to centered position
	fmt.Fprintf(tty, "\x1b7\x1b[%d;%dH", row+offsetRow, col+offsetCol)

	// Transmit and display via file path (reliable for kitty/ghostty)
	fmt.Fprintf(tty, "\x1b_Ga=T,t=f,f=100,c=%d,r=%d,q=2;%s\x1b\\", fitC, fitR, pathB64)

	// Restore cursor position
	fmt.Fprint(tty, "\x1b8")
}

// parseImageDim parses "988x606" into width, height. Returns 0,0 on failure.
func parseImageDim(dim string) (int, int) {
	var w, h int
	fmt.Sscanf(dim, "%dx%d", &w, &h)
	return w, h
}

// fitImage calculates cell cols/rows that fit within maxCols x maxRows
// while preserving the image aspect ratio. Cell aspect ratio is ~1:2
// (each cell is roughly twice as tall as it is wide in pixels).
func fitImage(imgW, imgH, maxCols, maxRows int) (int, int) {
	if imgW <= 0 || imgH <= 0 || maxCols <= 0 || maxRows <= 0 {
		return maxCols, maxRows
	}

	// Convert cell dimensions to a common pixel-like unit.
	// A cell is ~2x tall, so maxRows cells = maxRows*2 in "width units".
	areaW := float64(maxCols)
	areaH := float64(maxRows) * 2.0

	imgAspect := float64(imgW) / float64(imgH)

	// Fit within area preserving aspect ratio
	fitW := areaW
	fitH := fitW / imgAspect
	if fitH > areaH {
		fitH = areaH
		fitW = fitH * imgAspect
	}

	// Convert back to cell units
	cellCols := int(fitW)
	cellRows := int(fitH / 2.0)
	if cellCols < 1 {
		cellCols = 1
	}
	if cellRows < 1 {
		cellRows = 1
	}
	if cellCols > maxCols {
		cellCols = maxCols
	}
	if cellRows > maxRows {
		cellRows = maxRows
	}

	return cellCols, cellRows
}

// clearKittyImages removes all kitty graphics placements via /dev/tty.
func clearKittyImages() {
	cleanupTmpImage()
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	defer tty.Close()
	fmt.Fprint(tty, "\x1b_Ga=d,d=A\x1b\\")
}

// kittyImageClear returns the escape sequence to clear images (for final cleanup on stdout).
func kittyImageClear() string {
	return "\x1b_Ga=d,d=A\x1b\\"
}
