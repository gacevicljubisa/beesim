package result_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/result"
)

// writeFile writes a results file with one line for each text and returns its
// path. A text can have line breaks between its JSON values.
func writeFile(t *testing.T, texts ...string) string {
	t.Helper()
	var content strings.Builder
	for _, text := range texts {
		content.WriteString(strings.ReplaceAll(text, "\n", ""))
		content.WriteString("\n")
	}
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(content.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// loadLine returns the result of a file with one line.
func loadLine(t *testing.T, text string) result.Result {
	t.Helper()
	rows, err := result.Load(writeFile(t, text))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d results, want 1", len(rows))
	}
	return rows[0]
}

// batches returns a result of a made-up simulator that has no set of nodes
// with a role and does its work in batches.
func batches(run string, seed int64, setup ...result.Field) result.Result {
	return result.Result{
		Format: result.Format, Scenario: "s", Simulator: "batchsim", Run: run, Seed: seed,
		Setup: setup,
		Unit:  result.Unit{Name: "batch", Count: 10},
		Nodes: []result.NodeSet{
			{Name: "all", Count: 5, Version: "candidate", Bee: "v1", Metrics: result.Metrics{"synced": 100}},
		},
		Measured: []result.Value{{Name: "missing", Value: 0, Failure: true}},
	}
}

// withOrigin returns a result that also has a node with the role "origin".
func withOrigin(run string, seed int64, bee string) result.Result {
	r := batches(run, seed, must("size", "100"))
	r.Nodes = append(r.Nodes, result.NodeSet{
		Name: "origin", Role: "origin", Count: 1, Version: "candidate", Bee: bee,
		Attrs: []result.Field{field("kind", "light node")}, Metrics: result.Metrics{"sent": 20},
	})
	return r
}

func must(name, value string) result.Field {
	return result.Field{Name: name, Value: value, MustMatch: true}
}

func field(name, value string) result.Field {
	return result.Field{Name: name, Value: value}
}

// loadRun returns the results of one run of a file.
func loadRun(t *testing.T, path, run string) []result.Result {
	t.Helper()
	rows, err := result.LoadRun(path, run)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// wantRows fails unless rows are the wanted ones, each given as "<run> seed <seed>".
func wantRows(t *testing.T, rows []result.Result, want ...string) {
	t.Helper()
	var got []string
	for _, r := range rows {
		got = append(got, fmt.Sprintf("%s seed %d", r.Run, r.Seed))
	}
	if !slices.Equal(got, want) {
		t.Errorf("results: got %q, want %q", got, want)
	}
}

// wantTexts fails unless got has every one of the texts.
func wantTexts(t *testing.T, got string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(got, text) {
			t.Errorf("no %q in:\n%s", text, got)
		}
	}
}

// wantLine compares the first line of out that starts with the first word of
// want. The number of spaces between the words does not count.
func wantLine(t *testing.T, out, want string) {
	t.Helper()
	words := strings.Fields(want)
	for line := range strings.SplitSeq(out, "\n") {
		got := strings.Fields(line)
		if len(got) == 0 || got[0] != words[0] {
			continue
		}
		if !slices.Equal(got, words) {
			t.Errorf("got line %q, want %q in:\n%s", line, want, out)
		}
		return
	}
	t.Errorf("no line %q in:\n%s", want, out)
}
