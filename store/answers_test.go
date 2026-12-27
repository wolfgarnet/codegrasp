package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnswers(t *testing.T) {
	path := AnswersPath(filepath.Join(t.TempDir(), "goreview", "checks.json"))
	answers, err := OpenAnswers(path)
	require.NoError(t, err)
	_, ok := answers.Latest("a.go", "Check", "explain")
	assert.False(t, ok, "none yet")

	start := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	require.NoError(t, answers.Keep(Answer{Path: "a.go", Symbol: "Check", Kind: "explain", Question: "q", Hash: "h1", Text: "first", Written: start}))
	require.NoError(t, answers.Keep(Answer{Path: "a.go", Symbol: "Check", Kind: "why", Question: "w", Hash: "h1", Text: "why", Written: start}))
	require.NoError(t, answers.Keep(Answer{Path: "a.go", Symbol: "Check", Kind: "explain", Question: "q", Hash: "h2", Text: "again", Written: start.Add(time.Hour)}))

	reread, err := OpenAnswers(path)
	require.NoError(t, err)
	latest, ok := reread.Latest("a.go", "Check", "explain")
	require.True(t, ok)
	assert.Equal(t, "again", latest.Text, "the same question asked again replaces it")
	assert.Equal(t, "h2", latest.Hash)
	assert.Len(t, reread.list, 2)
	assert.True(t, reread.Has("a.go", "Check"))
	assert.False(t, reread.Has("a.go", "Other"))
	assert.False(t, reread.Has("b.go", "Check"))
}

func TestAnswersUnreadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "answers.json")
	require.NoError(t, os.WriteFile(path, []byte("{"), 0o644))
	_, err := OpenAnswers(path)
	assert.Error(t, err, "never read as none, or the next answer would wipe them")
}
