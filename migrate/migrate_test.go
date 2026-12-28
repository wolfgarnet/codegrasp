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
	assert.Contains(t, told, ".git/goreview is left alone: .git/grasp is used")
	assert.Contains(t, told, filepath.Join(fixture.user, "goreview")+" is left alone: "+filepath.Join(fixture.user, "grasp")+" is used")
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
