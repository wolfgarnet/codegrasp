package migrate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixture is a repository with a commit, kept under the old name: its
// checks, a pull request's refs and its worktree; and the user's settings.
type fixture struct {
	repository, common, user, commit string
}

func run(t *testing.T, directory string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", directory}, arguments...)...)
	command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@b", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@b")
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	return strings.TrimSpace(string(output))
}

func write(t *testing.T, path string, text string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	repository := filepath.Join(root, "repository")
	require.NoError(t, os.Mkdir(repository, 0o755))
	run(t, repository, "init", "-q")
	write(t, filepath.Join(repository, "main.go"), "package main\n")
	run(t, repository, "add", ".")
	run(t, repository, "commit", "-q", "-m", "first")
	commit := run(t, repository, "rev-parse", "HEAD")
	common := filepath.Join(repository, ".git")
	write(t, filepath.Join(common, oldName, "checks.json"), `{"checks":{}}`)
	write(t, filepath.Join(common, oldName, "config.yaml"), "context:\n  lines: 2\n")
	run(t, repository, "update-ref", oldRefs+"pr/7/head", commit)
	run(t, repository, "update-ref", oldRefs+"pr/7/seen", commit)
	run(t, repository, "worktree", "add", "-q", "--detach", filepath.Join(common, oldName, "pr", "7"), commit)
	user := filepath.Join(root, "config")
	write(t, filepath.Join(user, oldName, "config.yaml"), "display:\n  theme: dark\n")
	return fixture{repository: repository, common: common, user: user, commit: commit}
}

func TestRun(t *testing.T) {
	fixture := newFixture(t)
	told, err := Run(fixture.repository, fixture.user)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"Moved 2 pull request refs to refs/grasp/",
		"Moved .git/goreview to .git/grasp",
		"Moved " + filepath.Join(fixture.user, "goreview") + " to " + filepath.Join(fixture.user, "grasp"),
	}, told)

	checks, err := os.ReadFile(filepath.Join(fixture.common, newName, "checks.json"))
	require.NoError(t, err)
	assert.Equal(t, `{"checks":{}}`, string(checks), "the files intact")
	assert.NoDirExists(t, filepath.Join(fixture.common, oldName))
	assert.FileExists(t, filepath.Join(fixture.user, newName, "config.yaml"))
	assert.NoDirExists(t, filepath.Join(fixture.user, oldName))

	assert.Equal(t, fixture.commit, run(t, fixture.repository, "rev-parse", newRefs+"pr/7/seen"), "what was seen kept")
	assert.Empty(t, run(t, fixture.repository, "for-each-ref", oldRefs))

	worktree := filepath.Join(fixture.common, newName, "pr", "7")
	assert.Contains(t, run(t, fixture.repository, "worktree", "list"), worktree, "git knows where it is now")
	assert.Equal(t, fixture.commit, run(t, worktree, "rev-parse", "HEAD"), "and it works")

	again, err := Run(fixture.repository, fixture.user)
	require.NoError(t, err)
	assert.Empty(t, again, "nothing more to move")
}

func TestOldAndNewTogether(t *testing.T) {
	fixture := newFixture(t)
	write(t, filepath.Join(fixture.common, newName, "checks.json"), `{"new":true}`)
	write(t, filepath.Join(fixture.user, newName, "config.yaml"), "")
	run(t, fixture.repository, "update-ref", newRefs+"pr/7/seen", fixture.commit)
	told, err := Run(fixture.repository, fixture.user)
	require.NoError(t, err)
	assert.Contains(t, told, ".git/goreview is left alone: .git/grasp is used; delete .git/goreview to stop this notice")
	old := filepath.Join(fixture.user, "goreview")
	assert.Contains(t, told, old+" is left alone: "+filepath.Join(fixture.user, "grasp")+" is used; delete "+old+" to stop this notice")
	checks, err := os.ReadFile(filepath.Join(fixture.common, newName, "checks.json"))
	require.NoError(t, err)
	assert.Equal(t, `{"new":true}`, string(checks), "the new used")
	assert.FileExists(t, filepath.Join(fixture.common, oldName, "checks.json"), "the old untouched")
}

func TestFailedMove(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes anywhere")
	}
	fixture := newFixture(t)
	// The user's folder can't be written: the move fails, nothing lost.
	require.NoError(t, os.Chmod(fixture.user, 0o555))
	t.Cleanup(func() { _ = os.Chmod(fixture.user, 0o755) })
	_, err := Run(fixture.repository, fixture.user)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "moving "+filepath.Join(fixture.user, "goreview"))
	assert.FileExists(t, filepath.Join(fixture.user, oldName, "config.yaml"), "left where it was")
	assert.NoDirExists(t, filepath.Join(fixture.user, newName))
}

func TestTwoAtOnce(t *testing.T) {
	fixture := newFixture(t)
	var group sync.WaitGroup
	errs := make([]error, 2)
	for index := range errs {
		group.Add(1)
		go func() {
			defer group.Done()
			_, errs[index] = Run(fixture.repository, fixture.user)
		}()
	}
	group.Wait()
	for _, err := range errs {
		assert.NoError(t, err)
	}
	assert.FileExists(t, filepath.Join(fixture.common, newName, "checks.json"))
	assert.NoDirExists(t, filepath.Join(fixture.common, oldName))
	assert.Equal(t, fixture.commit, run(t, fixture.repository, "rev-parse", newRefs+"pr/7/head"))
}

// A folder under pr/ that isn't a worktree is said, the start goes on,
// and the worktrees that are fine are repaired.
func TestBadWorktreeFolder(t *testing.T) {
	fixture := newFixture(t)
	write(t, filepath.Join(fixture.common, oldName, "pr", "8", "stray.txt"), "not a worktree")
	// A listed worktree whose folder is broken: git can't repair it.
	run(t, fixture.repository, "worktree", "add", "-q", "--detach", filepath.Join(fixture.common, oldName, "pr", "9"), fixture.commit)
	require.NoError(t, os.Remove(filepath.Join(fixture.common, oldName, "pr", "9", ".git")))
	told, err := Run(fixture.repository, fixture.user)
	require.NoError(t, err, "the checks moved: a worktree is no reason to stop")
	assert.Contains(t, told, "Moved .git/goreview to .git/grasp")
	repaired := false
	for _, said := range told {
		if strings.HasPrefix(said, "Couldn't repair the worktree "+filepath.Join(fixture.common, newName, "pr", "9")) {
			repaired = true
		}
	}
	assert.True(t, repaired, "the broken one said: %v", told)
	worktree := filepath.Join(fixture.common, newName, "pr", "7")
	assert.Equal(t, fixture.commit, run(t, worktree, "rev-parse", "HEAD"), "the good one works")
	assert.FileExists(t, filepath.Join(fixture.common, newName, "pr", "8", "stray.txt"))
}

// A start stopped after the move and before the repair: the next one
// repairs the worktrees.
func TestRepairOnALaterStart(t *testing.T) {
	fixture := newFixture(t)
	require.NoError(t, os.Rename(filepath.Join(fixture.common, oldName), filepath.Join(fixture.common, newName)))
	told, err := Run(fixture.repository, fixture.user)
	require.NoError(t, err)
	assert.NotContains(t, told, "Moved .git/goreview to .git/grasp", "already moved")
	worktree := filepath.Join(fixture.common, newName, "pr", "7")
	assert.Contains(t, run(t, fixture.repository, "worktree", "list"), worktree)
	assert.NotContains(t, run(t, fixture.repository, "worktree", "list"), filepath.Join(fixture.common, oldName))
	assert.Equal(t, fixture.commit, run(t, worktree, "rev-parse", "HEAD"))
}

func TestOutsideARepository(t *testing.T) {
	told, err := Run(t.TempDir(), "")
	assert.NoError(t, err, "nothing to move, and nothing to say about it")
	assert.Empty(t, told)
}

func TestNothingToMove(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	run(t, repository, "init", "-q")
	told, err := Run(repository, "")
	require.NoError(t, err)
	assert.Empty(t, told)
}
