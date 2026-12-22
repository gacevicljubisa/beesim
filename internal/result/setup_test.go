package result_test

import (
	"testing"

	"github.com/gacevicljubisa/beesim/internal/result"
)

func TestRunLengths(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		counts []int
		values []string
		want   string
	}{
		{"two values", []int{3789, 421}, []string{"yes", "no"}, "3789 x yes, 421 x no"},
		{"equal neighbours", []int{100, 200}, []string{"8", "8"}, "300 x 8"},
		{"no nodes", nil, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := result.RunLengths(tc.counts, tc.values); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
