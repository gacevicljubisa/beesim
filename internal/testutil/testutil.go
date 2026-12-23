// Package testutil has the checks that the tests of several packages share. It
// imports only the standard library, so every package can use it in its tests.
package testutil

import (
	"strings"
	"testing"
)

// WantError fails unless err is an error that has every one of the texts.
func WantError(t testing.TB, err error, texts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want one with %q", texts)
	}
	for _, text := range texts {
		if !strings.Contains(err.Error(), text) {
			t.Errorf("error %q does not have %q", err, text)
		}
	}
}
