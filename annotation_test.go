package main

import (
	"bytes"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testPNGBytes(t *testing.T, variant int) []byte {
	t.Helper()
	// Two distinct valid 1x1 PNGs.
	b64 := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	if variant == 2 {
		b64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode test png: %v", err)
	}
	return data
}

func tempCliphistOps(t *testing.T, dbPath string) cliphistOps {
	t.Helper()
	return cliphistOps{
		list: func() ([]ClipEntry, error) {
			out, err := exec.Command("cliphist", "-db-path", dbPath, "list").Output()
			if err != nil {
				return nil, err
			}
			var entries []ClipEntry
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				if line == "" {
					continue
				}
				entries = append(entries, parseLine(line))
			}
			return entries, nil
		},
		decode: func(rawLine string) ([]byte, error) {
			cmd := exec.Command("cliphist", "-db-path", dbPath, "decode")
			cmd.Stdin = strings.NewReader(rawLine)
			return cmd.Output()
		},
		store: func(data []byte) error {
			cmd := exec.Command("cliphist", "-db-path", dbPath, "store")
			cmd.Stdin = bytes.NewReader(data)
			return cmd.Run()
		},
	}
}

func TestSattyCopyCommandPipesToWlCopyAndWritesOutput(t *testing.T) {
	tmpDir := t.TempDir()
	binDir := filepath.Join(tmpDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}

	copiedByWlCopy := filepath.Join(tmpDir, "wl-copy.png")
	argsFile := filepath.Join(tmpDir, "wl-copy.args")
	fakeWlCopy := filepath.Join(binDir, "wl-copy")
	script := "#!/bin/sh\nprintf '%s' \"$*\" > \"" + argsFile + "\"\ncat > \"" + copiedByWlCopy + "\"\n"
	if err := os.WriteFile(fakeWlCopy, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	copyOutPath := filepath.Join(tmpDir, "copied.png")
	pngData := testPNGBytes(t, 2)

	cmd := exec.Command("sh", "-c", sattyCopyCommand)
	cmd.Stdin = bytes.NewReader(pngData)
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+":"+os.Getenv("PATH"),
		"YOINK_COPY_OUT="+copyOutPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sattyCopyCommand failed: %v (%s)", err, string(out))
	}

	gotOut, err := os.ReadFile(copyOutPath)
	if err != nil {
		t.Fatalf("read copyOutPath: %v", err)
	}
	if !bytes.Equal(gotOut, pngData) {
		t.Fatalf("copyOutPath bytes mismatch: got %d bytes, want %d", len(gotOut), len(pngData))
	}

	if _, err := os.Stat(copyOutPath + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("expected temp file to be renamed away, got err=%v", err)
	}

	gotWlCopy, err := os.ReadFile(copiedByWlCopy)
	if err != nil {
		t.Fatalf("read wl-copy output: %v", err)
	}
	if !bytes.Equal(gotWlCopy, pngData) {
		t.Fatalf("wl-copy bytes mismatch: got %d bytes, want %d", len(gotWlCopy), len(pngData))
	}

	gotArgs, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read wl-copy args: %v", err)
	}
	if string(gotArgs) != "--type image/png" {
		t.Fatalf("unexpected wl-copy args: %q", string(gotArgs))
	}
}

func TestSyncCopiedImageWaitsForAsyncCliphistWatcherWithoutDoubleStore(t *testing.T) {
	if _, err := exec.LookPath("cliphist"); err != nil {
		t.Skip("cliphist not installed")
	}

	dbPath := filepath.Join(t.TempDir(), "db")
	ops := tempCliphistOps(t, dbPath)

	origPNG := testPNGBytes(t, 1)
	editedPNG := testPNGBytes(t, 2)

	if err := ops.store(origPNG); err != nil {
		t.Fatalf("store orig: %v", err)
	}
	prevTopID := latestCliphistID(ops)
	if prevTopID == "" {
		t.Fatal("expected non-empty prevTopID")
	}

	// Simulate wl-paste --watch cliphist store committing 60ms after Satty exits.
	storeCalls := 0
	wrappedOps := ops
	wrappedOps.store = func(data []byte) error {
		storeCalls++
		return ops.store(data)
	}

	done := make(chan error, 1)
	go func() {
		time.Sleep(60 * time.Millisecond)
		done <- ops.store(editedPNG)
	}()

	entries, newID := syncCopiedImageToCliphist(editedPNG, prevTopID, wrappedOps, 1000*time.Millisecond, 15*time.Millisecond)
	if err := <-done; err != nil {
		t.Fatalf("async store failed: %v", err)
	}

	if storeCalls != 0 {
		t.Fatalf("expected 0 fallback store calls when watcher succeeded, got %d", storeCalls)
	}
	if newID == "" || newID == prevTopID {
		t.Fatalf("expected new cliphist ID different from %q, got %q", prevTopID, newID)
	}
	if len(entries) != 2 || entries[0].ID != newID {
		t.Fatalf("unexpected entries after sync: %+v", entries)
	}
	decoded, err := ops.decode(entries[0].RawLine)
	if err != nil {
		t.Fatalf("decode synced entry: %v", err)
	}
	if !bytes.Equal(decoded, editedPNG) {
		t.Fatalf("decoded image does not match edited PNG")
	}
}

func TestSyncCopiedImageFallsBackToDirectStoreWhenWatcherAbsent(t *testing.T) {
	if _, err := exec.LookPath("cliphist"); err != nil {
		t.Skip("cliphist not installed")
	}

	dbPath := filepath.Join(t.TempDir(), "db")
	ops := tempCliphistOps(t, dbPath)

	origPNG := testPNGBytes(t, 1)
	editedPNG := testPNGBytes(t, 2)

	if err := ops.store(origPNG); err != nil {
		t.Fatalf("store orig: %v", err)
	}
	prevTopID := latestCliphistID(ops)

	entries, newID := syncCopiedImageToCliphist(editedPNG, prevTopID, ops, 50*time.Millisecond, 10*time.Millisecond)
	if newID == "" || newID == prevTopID {
		t.Fatalf("expected fallback store to create new ID != %q, got %q", prevTopID, newID)
	}
	if len(entries) != 2 || entries[0].ID != newID {
		t.Fatalf("unexpected entries after fallback store: %+v", entries)
	}
	decoded, err := ops.decode(entries[0].RawLine)
	if err != nil {
		t.Fatalf("decode fallback entry: %v", err)
	}
	if !bytes.Equal(decoded, editedPNG) {
		t.Fatalf("decoded fallback image mismatch")
	}
}

func TestSattyEditorClosedCancelReturnsImmediately(t *testing.T) {
	copyOutPath := filepath.Join(t.TempDir(), "copied.png")
	start := time.Now()
	msg := sattyEditorClosed(nil, copyOutPath, "213", cliphistOps{
		list: func() ([]ClipEntry, error) {
			t.Fatal("should not poll cliphist when user cancelled without copying")
			return nil, nil
		},
	})
	elapsed := time.Since(start)
	if elapsed > 100*time.Millisecond {
		t.Fatalf("cancel took too long: %v", elapsed)
	}
	closed, ok := msg.(editorClosedMsg)
	if !ok {
		t.Fatalf("expected editorClosedMsg, got %T", msg)
	}
	if closed.entries != nil || closed.selectID != "" {
		t.Fatalf("expected plain reload on cancel, got %+v", closed)
	}
}

func TestApplyLoadedEntriesSelectsNewEditedImage(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	oldEntry := parseLine("10\t[[ binary data 86 KiB png 1481x501 ]]")
	newEntry := parseLine("11\t[[ binary data 90 KiB png 800x400 ]]")

	meta := loadMetadata()
	m := newModel([]ClipEntry{oldEntry}, meta, SourceWindow{})
	m.searchInput = "1481"
	m.applyFilter()

	m.applyLoadedEntries([]ClipEntry{newEntry, oldEntry}, newEntry.ID)

	sel := m.selectedEntry()
	if sel == nil || sel.ID != newEntry.ID {
		t.Fatalf("expected cursor on new edited entry %q, got %+v", newEntry.ID, sel)
	}
	if m.searchInput != "" {
		t.Fatalf("expected search input cleared when it hid the new edited image, got %q", m.searchInput)
	}
}

func TestSyncCopiedIdenticalImageWaitsForNewCliphistID(t *testing.T) {
	if _, err := exec.LookPath("cliphist"); err != nil {
		t.Skip("cliphist not installed")
	}

	dbPath := filepath.Join(t.TempDir(), "db")
	ops := tempCliphistOps(t, dbPath)
	pngData := testPNGBytes(t, 1)

	if err := ops.store(pngData); err != nil {
		t.Fatalf("store orig: %v", err)
	}
	prevTopID := latestCliphistID(ops)

	storeCalls := 0
	wrappedOps := ops
	wrappedOps.store = func(data []byte) error {
		storeCalls++
		return ops.store(data)
	}

	done := make(chan error, 1)
	go func() {
		time.Sleep(50 * time.Millisecond)
		done <- ops.store(pngData)
	}()

	entries, newID := syncCopiedImageToCliphist(pngData, prevTopID, wrappedOps, 1000*time.Millisecond, 15*time.Millisecond)
	if err := <-done; err != nil {
		t.Fatalf("async store failed: %v", err)
	}
	if storeCalls != 0 {
		t.Fatalf("expected 0 fallback store calls, got %d", storeCalls)
	}
	if newID == "" || newID == prevTopID {
		t.Fatalf("expected new deduped ID != %q, got %q", prevTopID, newID)
	}
	if len(entries) != 1 || entries[0].ID != newID {
		t.Fatalf("expected 1 deduped entry with ID %q, got %+v", newID, entries)
	}
}
