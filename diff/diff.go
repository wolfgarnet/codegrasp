// Package diff runs git and gives its diff as pixframe's diff.File, one for
// each changed file.
//
// The diff is requested with enormous context, so every changed file arrives
// as one hunk holding the whole file: context, added and removed lines in file
// order. Folding unchanged code away is a display decision, made later.
package diff

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/wolfgarnet/pixframe/diff"
)

// fullContext is passed to -U so every hunk spans its whole file.
const fullContext = 1000000

// Load runs git diff in the repository at directory with the caller's
// arguments (a revision, a range, paths…) and parses the result.
func Load(directory string, arguments []string) ([]*diff.File, error) {
	command := []string{
		"-C", directory,
		"-c", "core.quotepath=off",
		// No textconv: the lines are the file's own, numbered as GitHub
		// numbers them, so a note can be placed on them there.
		"diff", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/",
		"-M", fmt.Sprintf("-U%d", fullContext),
	}
	command = append(command, arguments...)
	output, err := exec.Command("git", command...).Output()
	if err != nil {
		if exitError := (*exec.ExitError)(nil); errors.As(err, &exitError) {
			return nil, fmt.Errorf("git diff: %s: %w", strings.TrimSpace(string(exitError.Stderr)), err)
		}
		return nil, fmt.Errorf("git diff: %w", err)
	}
	return diff.Parse(bytes.NewReader(output))
}
