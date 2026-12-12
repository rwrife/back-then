package cli

import (
	"fmt"

	"github.com/rwrife/back-then/internal/peek"
)

func snippetsFor(paths []string) (map[string]string, error) {
	snippets := make(map[string]string, len(paths))
	for _, path := range paths {
		snippet, err := peek.Snippet(path)
		if err != nil {
			return nil, fmt.Errorf("read snippet for %s: %w", path, err)
		}
		snippets[path] = snippet
	}
	return snippets, nil
}
