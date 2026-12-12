// Package peek reads short, opt-in snippets from likely-text files.
package peek

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxBytes = 4096
	maxRunes = 80
)

var textExtensions = map[string]struct{}{
	".bash": {}, ".c": {}, ".cc": {}, ".cfg": {}, ".conf": {}, ".cpp": {},
	".css": {}, ".csv": {}, ".go": {}, ".h": {}, ".hh": {}, ".hpp": {},
	".html": {}, ".ini": {}, ".java": {}, ".js": {}, ".json": {}, ".jsx": {},
	".log": {}, ".md": {}, ".ps1": {}, ".py": {}, ".r": {}, ".rb": {},
	".rs": {}, ".sh": {}, ".sql": {}, ".svg": {}, ".toml": {}, ".ts": {},
	".tsx": {}, ".txt": {}, ".xml": {}, ".yaml": {}, ".yml": {},
}

// Snippet reads at most 4 KiB from an allowlisted text file and returns a
// sanitized, one-line preview. Missing, empty, unsupported, or binary files
// have no snippet.
func Snippet(path string) (string, error) {
	if _, ok := textExtensions[strings.ToLower(filepath.Ext(path))]; !ok {
		return "", nil
	}

	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", nil
	}
	if !utf8.Valid(data) {
		if len(data) != maxBytes {
			return "", nil
		}
		start := len(data) - 1
		for start > 0 && data[start]&0xC0 == 0x80 {
			start--
		}
		if utf8.FullRune(data[start:]) {
			return "", nil
		}
		data = data[:start]
		if !utf8.Valid(data) {
			return "", nil
		}
	}

	var clean strings.Builder
	for _, r := range string(data) {
		switch {
		case unicode.IsSpace(r):
			clean.WriteByte(' ')
		case unicode.IsControl(r):
			continue
		default:
			clean.WriteRune(r)
		}
	}
	words := strings.Fields(clean.String())
	if len(words) == 0 {
		return "", nil
	}
	runes := []rune(strings.Join(words, " "))
	if len(runes) > maxRunes {
		return string(runes[:maxRunes-1]) + "…", nil
	}
	return string(runes), nil
}
