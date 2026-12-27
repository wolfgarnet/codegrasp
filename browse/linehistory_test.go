package browse

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLineHistory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	top := t.TempDir()
	commit := func(date string, content string, message ...string) {
		require.NoError(t, os.WriteFile(filepath.Join(top, "a.txt"), []byte(content), 0o644))
		for _, arguments := range [][]string{{"add", "."}, append([]string{"commit", "-q"}, message...)} {
			command := exec.Command("git", arguments...)
			command.Dir = top
			command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
				"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com", "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
			output, err := command.CombinedOutput()
			require.NoError(t, err, string(output))
		}
	}
	command := exec.Command("git", "init", "-q")
	command.Dir = top
	require.NoError(t, command.Run())
	commit("2026-01-01T10:00:00", "one\ntwo\nthree\nfour\n", "-m", "Start")
	commit("2026-02-01T10:00:00", "one\nTWO\nthree\nfour\n", "-m", "Shout two", "-m", "Because it matters.")
	commit("2026-03-01T10:00:00", "one\nTWO\nthree\nFOUR\n", "-m", "Shout four")
	require.NoError(t, os.WriteFile(filepath.Join(top, "a.txt"), []byte("ONE\nTWO\nthree\nFOUR\n"), 0o644))

	commits, err := LineHistory(top, "", "a.txt", 1, 3, 5)
	require.NoError(t, err)
	var subjects []string
	for _, found := range commits {
		subjects = append(subjects, found.Subject)
	}
	assert.Equal(t, []string{"Shout two", "Start"}, subjects, "newest first; the line not committed left out; line 4's commit is not on lines 1–3")
	assert.Equal(t, "Because it matters.", commits[0].Body)

	commits, err = LineHistory(top, "", "a.txt", 1, 4, 1)
	require.NoError(t, err)
	require.Len(t, commits, 1, "at most most")
	assert.Equal(t, "Shout four", commits[0].Subject)

	_, err = LineHistory(top, "", "missing.txt", 1, 1, 5)
	assert.Error(t, err)
}
