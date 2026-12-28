package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/codegrasp/browse"
	"github.com/wolfgarnet/codegrasp/codeview"
	"github.com/wolfgarnet/codegrasp/config"
	"github.com/wolfgarnet/codegrasp/github"
	"github.com/wolfgarnet/codegrasp/navigate"
	"github.com/wolfgarnet/codegrasp/store"
)

// readingApp is marksRepository with answers kept, the reading questions
// set, and no gh.
func readingApp(t *testing.T) (*app, string, *memoryRangeNotes) {
	t.Helper()
	application, repository, notes := marksRepository(t)
	answers, err := store.OpenAnswers(filepath.Join(t.TempDir(), "answers.json"))
	require.NoError(t, err)
	application.answers = answers
	application.explain = config.Default().AI.Explain
	application.ghProgram = filepath.Join(t.TempDir(), "no-gh")
	return application, repository, notes
}

// menuItem is the context menu's entry at line starting with prefix.
func menuItem(t *testing.T, application *app, line int, prefix string) codeview.MenuItem {
	t.Helper()
	var labels []string
	for _, item := range application.contextMenu(codeview.Target{File: application.view.File(), Line: line, Change: -1}) {
		if strings.HasPrefix(item.Label, prefix) {
			return item
		}
		labels = append(labels, item.Label)
	}
	require.Failf(t, "no such entry", "%q not in %q", prefix, labels)
	return codeview.MenuItem{}
}

// transcript is the conversation on show, as text.
func transcript(application *app) string {
	var parts []string
	for _, part := range application.asker.transcript {
		parts = append(parts, part.text)
	}
	return strings.Join(parts, "\n")
}

func TestReadingQuestionsOnABrowsedFile(t *testing.T) {
	application, _, _ := readingApp(t)
	var labels []string
	for _, item := range application.contextMenu(codeview.Target{File: application.view.File(), Line: 3, Change: -1}) {
		labels = append(labels, item.Label)
	}
	for _, want := range []string{"Explain func Check", "Why is func Check here?", "How is func Check used?", "Improve func Check", "Ask about func Check…"} {
		assert.Contains(t, labels, want)
	}
	assert.NotContains(t, labels, "Explain this change")
}

func TestReadingAnswerIsKeptAndGoesStale(t *testing.T) {
	application, repository, notes := readingApp(t)
	menuItem(t, application, 3, "Why is").Action()
	waitForAnswer(t, application)

	prompt := application.lastAnswer() // the echo agent answers with its prompt
	assert.Contains(t, prompt, "read and understand", "worded for reading, not review")
	assert.NotContains(t, prompt, "Reviewing")
	assert.Contains(t, prompt, "mermaid", "asks for a picture where one helps")
	assert.Contains(t, prompt, "Add check", "the commit that last changed it")
	assert.Contains(t, prompt, "func Check(token string) bool")
	assert.Contains(t, prompt, "Why is this code here?")

	kept, ok := application.answers.Latest("check.go", "Check", kindWhy)
	require.True(t, ok, "the first answer is kept")
	assert.Equal(t, "echo", kept.Agent)
	assert.Equal(t, prompt, kept.Text)

	application.closeAsk()
	application.resetAsk()
	menuItem(t, application, 3, "Why is").Action()
	assert.False(t, application.asker.running, "a kept answer shows at once")
	assert.Contains(t, transcript(application), "Kept answer, by echo")
	assert.Equal(t, prompt, application.lastAnswer())

	application.saveAnswerAsNote()
	require.Len(t, notes.notes, 1, "saved as a note on the code")
	assert.Equal(t, "Check", notes.notes[0].Symbol)
	assert.Equal(t, prompt, notes.notes[0].Note)

	write(t, repository, "check.go", strings.Replace(tokenSource, `token != ""`, `len(token) > 2`, 1))
	rereadBrowsed(application)
	require.True(t, application.startBrowse("", "check.go", 0))
	application.resetAsk()
	menuItem(t, application, 3, "Why is").Action()
	assert.Contains(t, transcript(application), "may be stale")

	application.askAgain()
	waitForAnswer(t, application)
	assert.Contains(t, application.lastAnswer(), "len(token) > 2", "asked anew about the code as it is")
	fresh, ok := application.answers.Latest("check.go", "Check", kindWhy)
	require.True(t, ok)
	assert.NotEqual(t, kept.Hash, fresh.Hash, "kept again, for the new code")
}

func TestReadingSendsCallers(t *testing.T) {
	application, repository, _ := readingApp(t)
	write(t, repository, "use.go", "package shapes\n\nfunc Use() bool { return Check(\"x\") }\n")
	index, err := navigate.Load(context.Background(), repository, repository, nil)
	require.NoError(t, err)
	application.navigator.index = index

	menuItem(t, application, 3, "How is").Action()
	assert.False(t, application.asker.running, "the calls are worked out first")
	waitForCalls(t, application)
	waitForAnswer(t, application)
	prompt := application.lastAnswer()
	assert.Contains(t, prompt, "Where it is called from:\nuse.go:3 in Use")
	assert.Contains(t, prompt, "How is this used?")
	assert.True(t, application.answers.Has("check.go", "Check"))
}

func TestHistoryTextNamesPullRequests(t *testing.T) {
	folder := t.TempDir()
	program := filepath.Join(folder, "gh")
	write(t, folder, "gh", "#!/bin/sh\necho \"$*\" >> "+filepath.Join(folder, "log")+"\necho '[{\"number\": 7, \"title\": \"Tokens\", \"body\": \"Tokens must not be empty.\"}]'\n")
	require.NoError(t, os.Chmod(program, 0o755))
	commits := []browse.Commit{
		{Hash: "aaa", Short: "aaa", Author: "Ada", Subject: "Check tokens", Body: "Long story."},
		{Hash: "bbb", Short: "bbb", Author: "Ada", Subject: "Start"},
		{Hash: "ccc", Short: "ccc", Author: "Ada", Subject: "Earlier"},
	}
	text := historyText(commits, github.Client{Program: program, Directory: folder})
	assert.Contains(t, text, "- aaa 0001-01-01 Ada: Check tokens\n    Long story.\n    Pull request #7: Tokens\n      Tokens must not be empty.\n")
	asked, err := os.ReadFile(filepath.Join(folder, "log"))
	require.NoError(t, err)
	assert.Equal(t, maxPullBodies, strings.Count(string(asked), "\n"), "gh asked about the newest commits alone")
}

func TestOutlineDotsKeptAnswers(t *testing.T) {
	application, _ := outlineApp(t)
	answers, err := store.OpenAnswers(filepath.Join(t.TempDir(), "answers.json"))
	require.NoError(t, err)
	application.answers = answers
	require.NoError(t, answers.Keep(store.Answer{Path: "shape/shape.go", Symbol: "Total", Kind: kindExplain, Text: "sums"}))
	require.True(t, application.browseFile("shape/shape.go", 0, false))
	application.toggleOutline(true)
	labels := outlineLabels(application)
	assert.Contains(t, labels, "func   Total •")
	assert.Contains(t, labels, "type   Circle")
}
