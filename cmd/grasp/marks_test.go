package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/codegrasp/navigate"
	"github.com/wolfgarnet/codegrasp/review"
)

const tokenSource = `package shapes

// Check checks a token.
func Check(token string) bool {
	return token != ""
}

func Other() {}
`

// marksRepository is a Go module of one committed file, browsed in its
// working tree, with notes kept in memory as the store keeps them.
func marksRepository(t *testing.T) (*app, string, *memoryRangeNotes) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	folder := t.TempDir()
	application := groupsApp(t, folder, echoAgent)
	repository := filepath.Join(folder, "repository")
	require.NoError(t, os.MkdirAll(repository, 0o755))
	write(t, repository, "go.mod", "module example.com/shapes\n\ngo 1.22\n")
	write(t, repository, "check.go", tokenSource)
	for _, arguments := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-qm", "Add check"}} {
		command := exec.Command("git", arguments...)
		command.Dir = repository
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
			"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	notes := &memoryRangeNotes{}
	application.notes = notes
	application.navigator.rangeNotes = application.allRangeNotes
	application.loader.Directory = repository
	application.loader.Arguments = nil
	application.newCommitPicker(application.face)
	application.reloadReview("")
	require.True(t, application.startBrowse("", "check.go", 0))
	return application, repository, notes
}

func write(t *testing.T, folder string, name string, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644))
}

// rereadBrowsed forgets the files read, as a new browse would.
func rereadBrowsed(application *app) {
	application.browser.sources = map[string]*review.File{}
}

// markCheck marks func Check, lines 3–6 of tokenSource, with text.
func markCheck(t *testing.T, application *app, text string) {
	t.Helper()
	file := application.view.File()
	require.Equal(t, "check.go", file.Diff.NewPath)
	application.markUnit(file, 2, 5, "func Check")
	require.True(t, application.editor.isOpen())
	assert.Contains(t, application.editor.label.Label, "Mark func Check")
	application.finishNote(text, true)
}

// markLabels are the marks list's lines, colours left out.
func markLabels(application *app) []string {
	var labels []string
	for _, entry := range application.browser.marks.list.Entries() {
		label := application.markLabel(entry.(*markRow))
		labels = append(labels, strings.TrimSpace(stripColour(label)))
	}
	return labels
}

func stripColour(label string) string {
	for {
		start := strings.Index(label, "[color=")
		if start < 0 {
			return strings.ReplaceAll(label, "[/color]", "")
		}
		end := strings.Index(label[start:], "]")
		label = label[:start] + label[start+end+1:]
	}
}

func TestBrowseNoteIsKeptWithItsSymbol(t *testing.T) {
	application, _, notes := marksRepository(t)
	markCheck(t, application, "#auth Checks tokens")

	require.Len(t, notes.notes, 1)
	kept := notes.notes[0]
	assert.Equal(t, "check.go", kept.Path)
	assert.Equal(t, 3, kept.First)
	assert.Equal(t, 6, kept.Last)
	assert.Equal(t, "Check", kept.Symbol, "the declaration it is in")
	assert.Empty(t, kept.Revision, "the working tree")
	assert.Zero(t, kept.Pull)
	assert.Equal(t, []string{"auth"}, kept.Tags())

	placed := application.view.File().Placed
	require.Len(t, placed, 1, "shown on the file browsed")
	assert.Equal(t, 2, placed[0].First)
}

func TestBrowseNoteFollowsItsLines(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		first    int
		bySymbol bool
		lost     bool
	}{
		{
			name:   "lines added above",
			source: strings.Replace(tokenSource, "package shapes\n", "package shapes\n"+strings.Repeat("// filler\n", 60), 1),
			first:  62,
		},
		{
			name:   "its body edited: on its declaration",
			source: strings.Replace(tokenSource, `return token != ""`, `return len(token) > 3`, 1),
			first:  2, bySymbol: true,
		},
		{
			name:   "its declaration gone: lost",
			source: "package shapes\n\nfunc Other() {}\n",
			first:  -1, lost: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			application, repository, _ := marksRepository(t)
			markCheck(t, application, "#auth")
			write(t, repository, "check.go", test.source)
			rereadBrowsed(application)
			require.True(t, application.browseFile("check.go", 0, false))

			placed := application.view.File().Placed
			require.Len(t, placed, 1)
			assert.Equal(t, test.first, placed[0].First)
			assert.Equal(t, test.bySymbol, placed[0].BySymbol)
			assert.Equal(t, test.lost, placed[0].Lost())
		})
	}
}

func TestMarksList(t *testing.T) {
	application, repository, _ := marksRepository(t)
	markCheck(t, application, "#auth #db Checks tokens")
	write(t, repository, "other.go", "package shapes\n\n// Helper helps.\nfunc Helper() {}\n")
	rereadBrowsed(application)
	require.True(t, application.browseFile("other.go", 0, false))
	application.markUnit(application.view.File(), 2, 3, "func Helper")
	application.finishNote("#auth", true)
	note, ok := review.RangeNoteOn(application.view.File().Diff, 0, 0, false)
	require.True(t, ok)
	application.openRangeNote(application.view.File(), note)
	application.finishNote("Why a package of one?", true)

	application.toggleMarks()
	require.True(t, application.marksOpen())
	assert.Equal(t, application.browser.marks.list, application.left.Children()[2], "the marks in place of the tree")
	assert.Equal(t, []string{
		"#auth (2)",
		"check.go:3  Checks tokens",
		"other.go:3  Helper",
		"#db (1)",
		"check.go:3  Checks tokens",
		"Notes (1)",
		"other.go:1  Why a package of one?",
	}, markLabels(application), "by tag, then untagged; a mark alone says its declaration")

	application.pickMark(application.browser.marks.list.Entries()[2].(*markRow))
	assert.Equal(t, "other.go", application.view.File().Diff.NewPath, "a note opens its file")
	assert.Equal(t, 3, application.view.TopLine())

	application.pickMark(application.browser.marks.list.Entries()[3].(*markRow))
	assert.False(t, application.marksOpen(), "a tag shows the tree")
	assert.True(t, application.filtered())
	var paths []string
	for _, entry := range application.browser.list.Entries() {
		paths = append(paths, entry.(*browseRow).Path)
	}
	assert.Equal(t, []string{"check.go"}, paths, "only the files with #db")
	assert.Contains(t, application.browser.heading.Label, "#db")

	application.clearFilter()
	assert.False(t, application.filtered())
	assert.Len(t, application.browser.list.Entries(), 2, "every file again, as read on browsing: go.mod and check.go")

	application.toggleMarks()
	application.toggleMarks()
	assert.False(t, application.marksOpen(), "M again closes them")
	application.toggleMarks()
	application.openHistory(false)
	assert.False(t, application.marksOpen(), "the history takes their place")
}

func TestMarksListALostNote(t *testing.T) {
	application, repository, _ := marksRepository(t)
	markCheck(t, application, "#auth")
	write(t, repository, "check.go", "package shapes\n")
	rereadBrowsed(application)
	application.toggleMarks()
	assert.Equal(t, []string{"#auth (1)", "check.go:3  (lost) Check"}, markLabels(application))
}

func TestMarkFollowsItsDeclarationToAnotherFile(t *testing.T) {
	application, repository, notes := marksRepository(t)
	markCheck(t, application, "#auth")
	write(t, repository, "check.go", "package shapes\n\nfunc Other() {}\n")
	write(t, repository, "tokens.go", "package shapes\n\n// Check checks a token, again.\nfunc Check(token string) bool {\n\treturn len(token) > 3\n}\n")
	index, err := navigate.Load(context.Background(), repository, repository, nil)
	require.NoError(t, err)
	application.navigator.index = index
	rereadBrowsed(application)

	application.toggleMarks()
	require.Len(t, notes.notes, 1)
	assert.Equal(t, "tokens.go", notes.notes[0].Path, "kept where it moved")
	assert.Equal(t, 3, notes.notes[0].First)
	assert.Equal(t, []string{"#auth (1)", "tokens.go:3  Check"}, markLabels(application))
}

func TestMarksAreLeftOutOfTheReview(t *testing.T) {
	application, _, _ := marksRepository(t)
	markCheck(t, application, "#auth")
	application.stopBrowse()
	assert.Empty(t, review.WithoutMarks(application.allRangeNotes()), "a mark is not sent or exported")
}
