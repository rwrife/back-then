package peek

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTextFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSnippetTextAndSanitization(t *testing.T) {
	path := writeTextFile(t, "note.md", []byte("hello\n\tworld \x01!"))
	got, err := Snippet(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "hello world !" {
		t.Fatalf("Snippet() = %q, want %q", got, "hello world !")
	}
}

func TestSnippetSkipsUnsupportedBinaryAndInvalidUTF8(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"image.jpg", []byte("plain text")},
		{"binary.txt", []byte{'a', 0, 'b'}},
		{"invalid.txt", []byte{'a', 0xff, 'b'}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Snippet(writeTextFile(t, tc.name, tc.data))
			if err != nil {
				t.Fatal(err)
			}
			if got != "" {
				t.Fatalf("Snippet() = %q, want empty", got)
			}
		})
	}
}

func TestSnippetEmptyAndMissing(t *testing.T) {
	empty := writeTextFile(t, "empty.txt", nil)
	if got, err := Snippet(empty); err != nil || got != "" {
		t.Fatalf("Snippet(empty) = %q, %v; want empty, nil", got, err)
	}
	missing := filepath.Join(t.TempDir(), "missing.txt")
	if got, err := Snippet(missing); err != nil || got != "" {
		t.Fatalf("Snippet(missing) = %q, %v; want empty, nil", got, err)
	}
}

func TestSnippetCapsLargeFile(t *testing.T) {
	path := writeTextFile(t, "large.txt", []byte(strings.Repeat("a", maxBytes)+"hidden"))
	got, err := Snippet(path)
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(got)) != maxRunes || !strings.HasSuffix(got, "…") || strings.Contains(got, "hidden") {
		t.Fatalf("Snippet() = %q; want at most %d runes and a truncation marker", got, maxRunes)
	}
}
