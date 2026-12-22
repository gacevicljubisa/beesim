package beecode

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCopyPackage(t *testing.T) {
	t.Parallel()

	const (
		beeImport  = "example.com/bee/pkg/p"
		copyImport = "example.com/sim/versions/old/p"
	)
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "p")
	writeFiles(t, src, map[string]string{
		"a.go":            "package p\n\nimport (\n\t\"" + beeImport + "/internal/x\"\n\t\"" + beeImport + "/pb\"\n)\n",
		"a_test.go":       "package p\n",
		"notes.txt":       "notes",
		"mock/m.go":       "package mock\n",
		"pb/p.go":         "package pb\n",
		"internal/x/x.go": "package x\n",
	})
	copied, err := copyPackage(src, dst, map[string]string{beeImport: copyImport})
	if err != nil {
		t.Fatal(err)
	}

	var files []string
	err = fs.WalkDir(os.DirFS(dst), ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.go", "internal/x/x.go"}; !slices.Equal(files, want) {
		t.Errorf("files of the copy: got %q, want %q", files, want)
	}
	if !slices.Equal(copied, files) {
		t.Errorf("returned files: got %q, want %q", copied, files)
	}

	wantFile(t, filepath.Join(dst, "a.go"), "package p\n\nimport (\n\t\""+copyImport+"/internal/x\"\n\t\""+beeImport+"/pb\"\n)\n")
}

// Package a imports package b, and both are copied.
func TestCopyRewritesImportsBetweenCopies(t *testing.T) {
	t.Parallel()

	bee, dst := t.TempDir(), t.TempDir()
	writeFiles(t, bee, map[string]string{
		"pkg/a/a.go": `package a

import (
	"example.com/bee/pkg/b"
	"example.com/bee/pkg/b/pb"
	other "example.com/bee/pkg/b/sub"
)

const text = "example.com/bee/pkg/b"
`,
		"pkg/b/b.go":       "package b\n",
		"pkg/b/pb/b.go":    "package pb\n",
		"pkg/b/sub/sub.go": "package sub\n",
	})
	copies := map[string]string{
		"example.com/bee/pkg/a": "example.com/sim/versions/old/a",
		"example.com/bee/pkg/b": "example.com/sim/versions/old/b",
	}
	if _, err := copyPackage(filepath.Join(bee, "pkg/a"), dst, copies); err != nil {
		t.Fatal(err)
	}

	wantFile(t, filepath.Join(dst, "a.go"), `package a

import (
	"example.com/sim/versions/old/b"
	"example.com/bee/pkg/b/pb"
	other "example.com/sim/versions/old/b/sub"
)

const text = "example.com/bee/pkg/b"
`)
}

func TestImportInCopy(t *testing.T) {
	t.Parallel()

	copies := map[string]string{
		"bee/pkg/pull":     "sim/pull",
		"bee/pkg/pull/sub": "sim/sub",
	}
	for importPath, want := range map[string]string{
		"fmt":                     "fmt",
		"/fmt":                    "/fmt",
		"bee/pkg":                 "bee/pkg",
		"bee/pkg/puller":          "bee/pkg/puller", // only the start of the name is the same
		"bee/pkg/pull":            "sim/pull",
		"bee/pkg/pull/internal/x": "sim/pull/internal/x",
		"bee/pkg/pull/mock":       "bee/pkg/pull/mock",
		"bee/pkg/pull/pb":         "bee/pkg/pull/pb",
		"bee/pkg/pull/pb/x":       "bee/pkg/pull/pb/x",
		"bee/pkg/pull/x/pb":       "sim/pull/x/pb", // only pb directly below the package is left out
		"bee/pkg/pull/sub/x":      "sim/sub/x",     // the closest copied package
	} {
		if got := importInCopy(importPath, copies); got != want {
			t.Errorf("import %s: got %s, want %s", importPath, got, want)
		}
	}
}
