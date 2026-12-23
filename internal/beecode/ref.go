package beecode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CheckRef returns an error for a reference that is written as a path and is
// not a folder. Without it the path would go to the Go tool as a version.
func CheckRef(ref string) error {
	return checkRefFrom("", ref)
}

// LocalDir reports whether ref is the folder of a local Bee checkout, and
// returns its absolute path.
func LocalDir(ref string) (string, bool) {
	return localDirFrom("", ref)
}

// isPath reports whether ref is written as a local path (./, ../, /, ~).
func isPath(ref string) bool {
	return strings.HasPrefix(ref, ".") || strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "~")
}

// checkRefFrom is CheckRef for a path that is relative to the folder base.
func checkRefFrom(base, ref string) error {
	if _, ok := localDirFrom(base, ref); !ok && isPath(ref) {
		return fmt.Errorf("%s is not a folder", ref)
	}
	return nil
}

// localDirFrom is LocalDir for a path that is relative to the folder base. An
// empty base is the working folder of the process.
func localDirFrom(base, ref string) (string, bool) {
	if !isPath(ref) {
		return "", false
	}
	if ref == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			ref = home
		}
	} else if rest, ok := strings.CutPrefix(ref, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			ref = filepath.Join(home, rest)
		}
	}
	if !filepath.IsAbs(ref) {
		ref = filepath.Join(base, ref)
	}
	info, err := os.Stat(ref)
	if err != nil || !info.IsDir() {
		return "", false
	}
	abs, err := filepath.Abs(ref)
	return abs, err == nil
}

// localLabel names the code of a local checkout: the name of its folder and
// what git says about its commit ("-dirty" when it has changes).
func localLabel(dir string) string {
	label := "local:" + filepath.Base(dir)
	if out, err := output(dir, "git", "describe", "--always", "--dirty", "--tags"); err == nil {
		label += "@" + strings.TrimSpace(out)
	}
	return label
}

// findBee returns the Bee code of ref. It downloads the code when ref is not a
// local folder.
func findBee(root, ref string) (beeCode, error) {
	if dir, ok := localDirFrom(root, ref); ok {
		return beeCode{dir: dir, label: localLabel(dir)}, nil
	}
	return downloadBee(root, ref)
}

// downloadBee downloads the Bee module at ref. The label is its version: the
// tag, or the version that Go makes for a commit.
func downloadBee(root, ref string) (beeCode, error) {
	out, err := output(root, "go", "mod", "download", "-json", beeModule+"@"+ref)
	if err != nil {
		return beeCode{}, err
	}
	var m struct{ Dir, Version string }
	if err := json.Unmarshal([]byte(out), &m); err != nil || m.Dir == "" {
		return beeCode{}, fmt.Errorf("download %s@%s: no folder in %q", beeModule, ref, out)
	}
	return beeCode{dir: m.Dir, label: m.Version}, nil
}
