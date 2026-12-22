package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepoRoot(t *testing.T) {
	t.Parallel()

	before, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	got, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	if want := filepath.Join(before, "..", ".."); got != want {
		t.Errorf("root is %s, want %s", got, want)
	}
	if after != before {
		t.Errorf("the working folder is %s after the call, it was %s", after, before)
	}
}
