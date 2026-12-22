package beecode

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// output runs a command in the folder dir and returns its standard output. An
// error has the text of both outputs: "go mod download -json" reports a
// failure on standard output, other commands do it on standard error.
func output(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(stderr.String() + stdout.String())
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, text)
	}
	return stdout.String(), nil
}
