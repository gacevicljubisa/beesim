package beecode

import (
	"os"
	"path/filepath"
	"testing"
)

const validSimulator = `
about: a simulator for the test
bee-packages:
  - pkg/pushsync
traits:
  - name: OldNew
    about: New has one more argument
    file: pkg/pushsync/pushsync.go
    contains: "tolerance uint8,"
`

// writeFiles writes files, given as path and content, under dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	if got := readFile(t, path); got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", path, got, want)
	}
}
