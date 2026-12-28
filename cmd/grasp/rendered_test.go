package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLinkTarget(t *testing.T) {
	cases := []struct {
		name    string
		from    string
		target  string
		file    string
		line    int
		address string
		fails   bool
	}{
		{name: "beside", from: "docs/guide.md", target: "spec.md", file: "docs/spec.md"},
		{name: "up", from: "docs/guide.md", target: "../cmd/main.go", file: "cmd/main.go"},
		{name: "from the top", from: "docs/guide.md", target: "/go.mod", file: "go.mod"},
		{name: "an answer's", from: "", target: "navigate/calls.go", file: "navigate/calls.go"},
		{name: "a line cited", from: "", target: "navigate/calls.go:42", file: "navigate/calls.go", line: 42},
		{name: "a line linked", from: "", target: "navigate/calls.go#L7-L9", file: "navigate/calls.go", line: 7},
		{name: "a section", from: "README.md", target: "docs/guide.md#keys", file: "docs/guide.md"},
		{name: "escaped", from: "", target: "my%20notes.md", file: "my notes.md"},
		{name: "the web", from: "README.md", target: "https://example.com/a", address: "https://example.com/a"},
		{name: "mail", from: "README.md", target: "mailto:someone@example.com", address: "mailto:someone@example.com"},
		{name: "out of the repository", from: "README.md", target: "../elsewhere.md", fails: true},
		{name: "this page's section", from: "README.md", target: "#keys", fails: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			file, line, address, err := linkTarget(test.from, test.target)
			if test.fails {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.file, file)
			assert.Equal(t, test.line, line)
			assert.Equal(t, test.address, address)
		})
	}
}

func TestMarkdownBrowsedRendered(t *testing.T) {
	application, _ := browseRepository(t)
	application.toggleBrowse()
	require.True(t, application.browseFile("README.md", 0, true))
	application.syncMarkdown()
	require.NotNil(t, application.rendered)
	shown := application.rendered.document
	assert.Contains(t, application.right.Children(), shown, "the document in the code's place")
	assert.NotContains(t, application.right.Children(), application.view)
	assert.Contains(t, shown.Shown(), "README.md line")

	application.toggleMarkdown()
	application.syncMarkdown()
	assert.Contains(t, application.right.Children(), application.view, "m: the source")
	assert.NotContains(t, application.right.Children(), shown)

	application.toggleMarkdown()
	application.syncMarkdown()
	assert.Contains(t, application.right.Children(), shown, "m again: rendered")

	application.openLink("README.md", "pkg/b.go#L3")
	application.syncMarkdown()
	assert.Equal(t, "pkg/b.go", application.view.File().Diff.Path(), "a link opens the file")
	assert.Contains(t, application.right.Children(), application.view, "as code")

	application.goBack()
	application.syncMarkdown()
	assert.Equal(t, "README.md", application.view.File().Diff.Path())
	assert.Contains(t, application.right.Children(), shown, "back: rendered again")

	application.toggleBrowse()
	application.syncMarkdown()
	assert.Contains(t, application.right.Children(), application.view, "the review shows code")
}

func TestTranscriptMarkdown(t *testing.T) {
	text := transcriptMarkdown([]askPart{
		{kind: questionPart, text: "Why *this*?"},
		{kind: answerPart, text: "Because:\n\n```mermaid\ngraph LR\n  a --> b\n```"},
		{kind: noticePart, text: "Stopped.\nAgain."},
	})
	assert.Equal(t, "**› Why \\*this\\*?**\n\nBecause:\n\n```mermaid\ngraph LR\n  a --> b\n```\n\n> Stopped\\.\n> Again\\.", text)
}

func TestMarkdownReviewedRendered(t *testing.T) {
	application, repository := browseRepository(t)
	require.NoError(t, os.WriteFile(filepath.Join(repository, "README.md"), []byte("# Changed\n\nNew words.\n"), 0o644))
	application.loader.Arguments = nil // the uncommitted changes
	application.reloadReview("")
	index := -1
	for at, file := range application.view.Review().Files {
		if file.Diff.Path() == "README.md" {
			index = at
		}
	}
	require.NotEqual(t, -1, index)
	application.view.ShowFile(index)
	application.syncMarkdown()
	assert.Contains(t, application.right.Children(), application.view, "a review shows the diff")

	application.toggleMarkdown()
	application.syncMarkdown()
	require.NotNil(t, application.rendered)
	shown := application.rendered.document.Shown()
	assert.Contains(t, application.right.Children(), application.rendered.document, "m: rendered")
	assert.Contains(t, shown, "New words.", "the file after the change")
	assert.NotContains(t, shown, "README.md line", "without the lines removed")

	application.toggleMarkdown()
	application.syncMarkdown()
	assert.Contains(t, application.right.Children(), application.view, "m again: the diff")
}
