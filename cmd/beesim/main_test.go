package main

import (
	"errors"
	"fmt"
	"testing"
)

func TestExitStatus(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"failure", errors.New("no such file"), 1},
		{"interrupted", errInterrupted, 130},
		{"wrapped interrupted", fmt.Errorf("run: %w", errInterrupted), 130},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := exitStatus(tc.err); got != tc.want {
				t.Errorf("got %d, want %d", got, tc.want)
			}
		})
	}
}
