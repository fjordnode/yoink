package main

import "testing"

func TestImagePreviewRectNeverOverlapsHeaderOrHints(t *testing.T) {
	dims := [][2]int{
		{1084, 1256}, // portrait poster
		{1913, 1447}, // landscape
		{500, 500},   // square
		{100, 2000},  // very tall
		{2000, 100},  // very wide
		{0, 0},       // unknown dimensions
	}

	sizes := [][2]int{
		{120, 40},
		{100, 30},
		{80, 24},
		{40, 8},
		{40, 6},
	}

	for _, sz := range sizes {
		w, h := sz[0], sz[1]

		// Split preview mode
		col, row, cols, rows := imagePreviewRect(w, h, false)
		if cols <= 0 || rows <= 0 {
			t.Fatalf("split(%dx%d): expected positive rect, got col=%d row=%d cols=%d rows=%d", w, h, col, row, cols, rows)
		}
		for _, d := range dims {
			fitC, fitR := fitImage(d[0], d[1], cols, rows)
			offsetCol := (cols - fitC) / 2
			offsetRow := (rows - fitR) / 2
			top := row + offsetRow
			bottom := top + fitR - 1
			left := col + offsetCol
			right := left + fitC - 1

			if top <= 4 {
				t.Fatalf("split(%dx%d) img %dx%d: top row %d overlaps search/metadata (<=4)", w, h, d[0], d[1], top)
			}
			if bottom >= h {
				t.Fatalf("split(%dx%d) img %dx%d: bottom row %d overlaps keybind hints (h=%d)", w, h, d[0], d[1], bottom, h)
			}
			if right > w {
				t.Fatalf("split(%dx%d) img %dx%d: right col %d exceeds width %d", w, h, d[0], d[1], right, w)
			}
		}

		// Full preview mode
		col, row, cols, rows = imagePreviewRect(w, h, true)
		if cols <= 0 || rows <= 0 {
			t.Fatalf("full(%dx%d): expected positive rect, got col=%d row=%d cols=%d rows=%d", w, h, col, row, cols, rows)
		}
		for _, d := range dims {
			fitC, fitR := fitImage(d[0], d[1], cols, rows)
			offsetCol := (cols - fitC) / 2
			offsetRow := (rows - fitR) / 2
			top := row + offsetRow
			bottom := top + fitR - 1
			right := col + offsetCol + fitC - 1

			if top < 2 {
				t.Fatalf("full(%dx%d) img %dx%d: top row %d < 2", w, h, d[0], d[1], top)
			}
			if bottom >= h {
				t.Fatalf("full(%dx%d) img %dx%d: bottom row %d overlaps keybind hints (h=%d)", w, h, d[0], d[1], bottom, h)
			}
			if right > w {
				t.Fatalf("full(%dx%d) img %dx%d: right col %d exceeds width %d", w, h, d[0], d[1], right, w)
			}
		}
	}
}

func TestImagePreviewRectTooSmallReturnsEmpty(t *testing.T) {
	col, row, cols, rows := imagePreviewRect(40, 5, false)
	if col != 0 || row != 0 || cols != 0 || rows != 0 {
		t.Fatalf("expected empty rect for tiny split terminal, got (%d,%d,%d,%d)", col, row, cols, rows)
	}
	col, row, cols, rows = imagePreviewRect(40, 3, true)
	if col != 0 || row != 0 || cols != 0 || rows != 0 {
		t.Fatalf("expected empty rect for tiny full terminal, got (%d,%d,%d,%d)", col, row, cols, rows)
	}
}
