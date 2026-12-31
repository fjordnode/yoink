package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// cliphist format: [[ binary data 169 KiB png 988x606 ]]
var imagePattern = regexp.MustCompile(`^\[\[ binary data (\d+ \w+) (\w+) (\d+x\d+) \]\]$`)

type ClipEntry struct {
	ID        string // numeric cliphist ID, or "snippet:{id}" for saved
	RawLine   string // full line from cliphist list (id\tpreview)
	Preview   string // preview text (after tab)
	IsImage   bool
	ImageFmt  string // e.g. "png", "jpg"
	ImageDim  string // e.g. "840x265"
	ImageSize string // e.g. "169 KiB"
	// Snippet fields
	IsSaved     bool
	SnippetID   string
	SavedSource string
	SavedTime   time.Time
}

func cliphistList() ([]ClipEntry, error) {
	out, err := exec.Command("cliphist", "list").Output()
	if err != nil {
		return nil, fmt.Errorf("cliphist list: %w", err)
	}

	var entries []ClipEntry
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		entry := parseLine(line)
		entries = append(entries, entry)
	}
	return entries, nil
}

func parseLine(line string) ClipEntry {
	e := ClipEntry{RawLine: line}

	idx := strings.IndexByte(line, '\t')
	if idx > 0 {
		e.ID = line[:idx]
		e.Preview = line[idx+1:]
	} else {
		e.ID = line
		e.Preview = line
	}
	e.Preview = sanitizeLine(e.Preview)

	if m := imagePattern.FindStringSubmatch(e.Preview); m != nil {
		e.IsImage = true
		e.ImageSize = m[1]
		e.ImageFmt = m[2]
		e.ImageDim = m[3]
	}

	return e
}

func decodeEntry(e ClipEntry, snippets *SnippetStore) ([]byte, error) {
	if e.IsSaved {
		return snippets.readData(e.SnippetID)
	}
	return cliphistDecode(e.RawLine)
}

func cliphistDecode(rawLine string) ([]byte, error) {
	cmd := exec.Command("cliphist", "decode")
	cmd.Stdin = strings.NewReader(rawLine)
	return cmd.Output()
}

func cliphistDelete(rawLine string) error {
	cmd := exec.Command("cliphist", "delete")
	cmd.Stdin = strings.NewReader(rawLine)
	return cmd.Run()
}

func cliphistStore(data []byte) error {
	cmd := exec.Command("cliphist", "store")
	cmd.Stdin = bytes.NewReader(data)
	return cmd.Run()
}

type cliphistOps struct {
	list   func() ([]ClipEntry, error)
	decode func(string) ([]byte, error)
	store  func([]byte) error
}

var defaultCliphistOps = cliphistOps{
	list:   cliphistList,
	decode: cliphistDecode,
	store:  cliphistStore,
}
