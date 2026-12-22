package pushsync

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/beecode"
	"github.com/gacevicljubisa/beesim/internal/testutil"
)

const versionTemplate = "version.go.tmpl"

// The template follows the trait: pushsync.New of Bee v2.8.3 and older has one
// more argument, and its nodes get the older peer selection.
func TestTemplateRendersTrait(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		trait bool
		want  []string
	}{
		{name: "older API", trait: true, want: []string{"a.Stabilizer, 1)", "OldClosestPeer: true"}},
		{name: "current API", trait: false, want: []string{"a.Stabilizer)", "OldClosestPeer: false"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, err := beecode.RenderVersionFile(versionTemplate, versionFile(map[string]bool{"ShallowReceiptTolerance": tc.trait}))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(string(code), want) {
					t.Errorf("the version file does not have %q:\n%s", want, code)
				}
			}
			if _, err := parser.ParseFile(token.NewFileSet(), "version_gen.go", code, parser.AllErrors); err != nil {
				t.Errorf("the version file is not Go code: %v\n%s", err, code)
			}
		})
	}
}

func TestTemplateNeedsTrait(t *testing.T) {
	t.Parallel()

	_, err := beecode.RenderVersionFile(versionTemplate, versionFile(nil))
	testutil.WantError(t, err, "ShallowReceiptTolerance")
}

func versionFile(traits map[string]bool) beecode.VersionFile {
	return beecode.VersionFile{
		Name:     "v1",
		Bee:      "v1.0.0",
		Packages: map[string]string{"pkg/pushsync": "example.com/bee/pkg/pushsync"},
		Traits:   traits,
	}
}
