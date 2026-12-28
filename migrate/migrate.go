// Package migrate carries what was kept under the tool's old name to its
// new places: the repository's folder in .git, the pull requests' refs
// and worktrees, and the user's settings. Each step can run again, or at
// once from a second window, and do no harm.
package migrate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The old and new names of the folders and refs.
const (
	oldName = "goreview"
	newName = "grasp"
	oldRefs = "refs/" + oldName + "/"
	newRefs = "refs/" + newName + "/"
)

// Run moves what the repository at directory and the user's settings in
// userConfig (os.UserConfigDir, "" for none) kept under the old name.
// It gives what it did, or left alone, to tell the user. An error
// leaves what failed where it was, so nothing is read as empty.
func Run(directory string, userConfig string) ([]string, error) {
	output, err := git(directory, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, fmt.Errorf("finding the git directory: %w", err)
	}
	common := strings.TrimSpace(output)
	var told []string
	moved, err := moveRefs(directory)
	if err != nil {
		return nil, err
	}
	if moved > 0 {
		told = append(told, fmt.Sprintf("Moved %d pull request refs to %s", moved, newRefs))
	}
	said, err := moveFolder(filepath.Join(common, oldName), filepath.Join(common, newName), ".git/")
	if err != nil {
		return told, err
	}
	if said != "" {
		told = append(told, said)
		if strings.HasPrefix(said, "Moved") {
			if err := repairWorktrees(directory, filepath.Join(common, newName, "pr")); err != nil {
				return told, err
			}
		}
	}
	if userConfig != "" {
		said, err := moveFolder(filepath.Join(userConfig, oldName), filepath.Join(userConfig, newName), "")
		if err != nil {
			return told, err
		}
		if said != "" {
			told = append(told, said)
		}
	}
	return told, nil
}

// moveFolder renames old to new when only old is there. A rename in one
// folder is all or nothing; a second window that loses the race finds
// new there and old gone, which is as good. Both there: new is used, and
// old is left alone, which it says. shown prefixes the folders' names.
func moveFolder(old string, new string, shown string) (string, error) {
	oldShown, newShown := shown+filepath.Base(old), shown+filepath.Base(new)
	if shown == "" {
		oldShown, newShown = old, new
	}
	oldThere, err := exists(old)
	if err != nil || !oldThere {
		return "", err
	}
	newThere, err := exists(new)
	if err != nil {
		return "", err
	}
	if newThere {
		return fmt.Sprintf("%s is left alone: %s is used", oldShown, newShown), nil
	}
	if err := os.Rename(old, new); err != nil {
		if movedThere, _ := exists(new); movedThere {
			if stillThere, _ := exists(old); !stillThere {
				return "", nil // another window moved it
			}
		}
		return "", fmt.Errorf("moving %s to %s: %w", old, new, err)
	}
	return fmt.Sprintf("Moved %s to %s", oldShown, newShown), nil
}

// moveRefs renames every ref under refs/goreview/ to refs/grasp/, as one
// transaction: all move or none. A ref already at its new name keeps
// its value there, and the old one goes.
func moveRefs(directory string) (int, error) {
	output, err := git(directory, "for-each-ref", "--format=%(objectname) %(refname)", oldRefs)
	if err != nil {
		return 0, fmt.Errorf("listing the refs to move: %w", err)
	}
	var commands strings.Builder
	count := 0
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		object, name, found := strings.Cut(line, " ")
		if !found {
			continue
		}
		moved := newRefs + strings.TrimPrefix(name, oldRefs)
		// Create only when missing: zero as the old value says so.
		if _, err := git(directory, "rev-parse", "--verify", "--quiet", moved); err != nil {
			fmt.Fprintf(&commands, "create %s %s\n", moved, object)
		}
		fmt.Fprintf(&commands, "delete %s %s\n", name, object)
		count++
	}
	if count == 0 {
		return 0, nil
	}
	command := exec.Command("git", "-C", directory, "update-ref", "--stdin")
	command.Stdin = strings.NewReader(commands.String())
	if output, err := command.CombinedOutput(); err != nil {
		if left, _ := git(directory, "for-each-ref", "--count=1", oldRefs); strings.TrimSpace(left) == "" {
			return 0, nil // another window moved them
		}
		return 0, fmt.Errorf("moving the refs: %s: %w", strings.TrimSpace(string(output)), err)
	}
	return count, nil
}

// repairWorktrees tells git where the pull requests' worktrees are now:
// it keeps each one's path, and a moved one is lost to it until repaired.
func repairWorktrees(directory string, folder string) error {
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", folder, err)
	}
	arguments := []string{"worktree", "repair"}
	for _, entry := range entries {
		if entry.IsDir() {
			arguments = append(arguments, filepath.Join(folder, entry.Name()))
		}
	}
	if len(arguments) == 2 {
		return nil
	}
	if _, err := git(directory, arguments...); err != nil {
		return fmt.Errorf("repairing the pull requests' worktrees: %w", err)
	}
	return nil
}

// exists says a path is there; an error other than its absence is one.
func exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("looking at %s: %w", path, err)
	}
	return true, nil
}

// git runs git in directory and gives its output; its error says what
// git said.
func git(directory string, arguments ...string) (string, error) {
	output, err := exec.Command("git", append([]string{"-C", directory}, arguments...)...).Output()
	if err != nil {
		if exitError := (*exec.ExitError)(nil); errors.As(err, &exitError) {
			return "", fmt.Errorf("git %s: %s: %w", arguments[0], strings.TrimSpace(string(exitError.Stderr)), err)
		}
		return "", fmt.Errorf("git %s: %w", arguments[0], err)
	}
	return string(output), nil
}
