package beecode

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// When more than one case of a select is ready, Go takes a random one. The
// runtime builds the random order in the function selectgo. With orderedSelect
// in the place of randomSelect the order depends only on the code.
const (
	selectFile    = "src/runtime/select.go"
	randomSelect  = "j := cheaprandn(uint32(norder + 1))"
	orderedSelect = "j := uint32(norder)"
)

// goCopyPrefix is the start of the name of a Go copy, in the build folder. The
// name ends with the Go version.
const goCopyPrefix = "goroot-"

// DeterministicGo returns the folder of a copy of the Go toolchain whose select
// is not random. The copy is of the Go version that builds the code of Prepare,
// so call Prepare first. A copy that an earlier run made is used again.
//
// It is a copy of the whole toolchain because the Go tool refuses an overlay
// for a file in the module cache, and that is where it keeps the toolchains
// that it downloads. The original does not change.
func DeterministicGo(root string) (string, error) {
	// in the build folder, go.mod of the candidate selects the Go version
	out, err := output(filepath.Join(root, buildDir), "go", "env", "GOROOT", "GOVERSION")
	if err != nil {
		return "", err
	}
	source, version, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if source == "" || version == "" {
		return "", fmt.Errorf("go env gives no GOROOT or no GOVERSION: %q", out)
	}
	return copyGo(filepath.Join(root, buildDir), source, version)
}

// GoTool returns the go command of the toolchain in goroot, and the environment
// that keeps it from starting another toolchain. An empty goroot is the Go of
// the caller.
func GoTool(goroot string) (command string, env []string) {
	if goroot == "" {
		return "go", nil
	}
	bin := filepath.Join(goroot, "bin")
	return filepath.Join(bin, "go"), []string{
		"GOROOT=" + goroot,
		"GOTOOLCHAIN=local",
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
}

var notInFolderName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// copyGo copies the toolchain source to a folder in dir, with the changed line.
// A complete copy has its final name, so an interrupted one is never used.
func copyGo(dir, source, version string) (string, error) {
	original, err := os.ReadFile(filepath.Join(source, selectFile))
	if err != nil {
		return "", err
	}
	changed, err := orderSelect(original)
	if err != nil {
		return "", fmt.Errorf("%s of %s: %w", selectFile, version, err)
	}
	goroot := filepath.Join(dir, goCopyPrefix+notInFolderName.ReplaceAllString(version, "-"))
	if have, err := os.ReadFile(filepath.Join(goroot, selectFile)); err == nil && bytes.Equal(have, changed) {
		return goroot, nil
	}

	// this name has no goCopyPrefix: the next Prepare removes a rest of it
	tmp, err := os.MkdirTemp(dir, "tmp-goroot-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := copyTree(source, tmp); err != nil {
		return "", fmt.Errorf("copy %s: %w", version, err)
	}
	if err := os.WriteFile(filepath.Join(tmp, selectFile), changed, 0o644); err != nil {
		return "", err
	}
	if err := os.RemoveAll(goroot); err != nil {
		return "", err
	}
	return goroot, os.Rename(tmp, goroot)
}

// orderSelect returns the code of selectFile with the changed line.
func orderSelect(code []byte) ([]byte, error) {
	if n := bytes.Count(code, []byte(randomSelect)); n != 1 {
		return nil, fmt.Errorf("the line %q is there %d times, want 1: a deterministic run does not support this Go version", randomSelect, n)
	}
	return bytes.Replace(code, []byte(randomSelect), []byte(orderedSelect), 1), nil
}

// copyTree copies the folder src to dst. The copy is writable, also when src
// is not. It has files in the place of links: a write to the copy must never
// reach the original.
func copyTree(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, entry := range entries {
		from, to := filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())
		info, err := os.Stat(from)
		if err != nil {
			return err
		}
		if info.IsDir() {
			err = copyTree(from, to)
		} else {
			err = copyFile(from, to, info.Mode().Perm()|0o600)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
