package requests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var source = []string{
	"package shapes",
	"",
	"// Check checks a token.",
	"func Check(token string) bool {",
	"\treturn token != \"\"",
	"}",
}

func sample() Request {
	return Request{
		Title: "Reject short tokens", Status: Open,
		Written: time.Date(2026, 12, 27, 14, 5, 0, 0, time.Local), Author: "Ada",
		Repository: "shapes", Revision: "abc1234",
		Intent:      "Tokens under three characters are guesses.\nReject them.",
		Targets:     []Target{NewTarget("check.go", source, 2, 5, "Check")},
		Constraints: []string{"the signature of Check"},
		Acceptance:  []string{"a test with a two-character token"},
		Context:     "- Callers: `Use` in use.go:3",
	}
}

func TestMarkdown(t *testing.T) {
	want := "# Change request: Reject short tokens\n\n" +
		"Status: open\nWritten: 2026-12-27 14:05 by Ada\nRepository: shapes @ abc1234\n\n" +
		"## Intent\nTokens under three characters are guesses.\nReject them.\n\n" +
		"## Targets\n### `check.go` lines 3–6, `Check`\n" +
		"Text hash: `" + Hash(source[2:6]) + "`\n" +
		"```go\n// Check checks a token.\nfunc Check(token string) bool {\n\treturn token != \"\"\n}\n```\n\n" +
		"## Constraints\n- the signature of Check\n\n" +
		"## Acceptance\n- a test with a two-character token\n\n" +
		"## Context\n- Callers: `Use` in use.go:3\n"
	assert.Equal(t, want, Markdown(sample()))
}

func TestParseReadsBack(t *testing.T) {
	tests := []struct {
		name    string
		request Request
	}{
		{"one target", sample()},
		{"several targets, a line alone, code with a fence in it", func() Request {
			request := sample()
			request.Targets = append(request.Targets,
				Target{Path: "README.md", First: 4, Last: 4, Language: "markdown", Text: "```go\nx\n```", Hash: "h"},
				NewTarget("use.go", []string{"package shapes", "func Use() {}"}, 1, 1, ""))
			request.Context = ""
			request.Constraints = nil
			return request
		}()},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := Parse(Markdown(test.request))
			require.NoError(t, err)
			assert.Equal(t, test.request, parsed)
		})
	}
	_, err := Parse("# Something else\n")
	assert.Error(t, err)
}

func TestLocate(t *testing.T) {
	target := NewTarget("check.go", source, 2, 5, "Check")
	tests := []struct {
		name  string
		lines []string
		first int
		state State
	}{
		{"as written", source, 3, Same},
		{"moved down", append([]string{"// header", ""}, source...), 5, Moved},
		{"edited", append(append([]string{}, source[:4]...), "\treturn len(token) > 2", "}"), 3, Changed},
		{"file shorter", source[:2], 3, Changed},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			first, state := Locate(target, test.lines)
			assert.Equal(t, test.state, state)
			assert.Equal(t, test.first, first)
		})
	}
}

func TestDraft(t *testing.T) {
	request := Request{}
	require.NoError(t, Draft(&request, "Title: Reject short tokens\n\nThey are guesses.\n- Keep: the signature\nDone when: a test passes\n"))
	assert.Equal(t, "Reject short tokens", request.Title)
	assert.Equal(t, "They are guesses.", request.Intent)
	assert.Equal(t, []string{"the signature"}, request.Constraints)
	assert.Equal(t, []string{"a test passes"}, request.Acceptance)

	again := Request{}
	require.NoError(t, Draft(&again, DraftText(request)))
	assert.Equal(t, request, again, "the text edited reads back")

	assert.Error(t, Draft(&Request{}, "  \n"))
	alone := Request{}
	require.NoError(t, Draft(&alone, "Fix it"))
	assert.Equal(t, "Fix it", alone.Intent, "a title alone is the intent too")
}

func TestSaveListAndStatus(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "requests")
	first := sample()
	require.NoError(t, Save(directory, &first))
	assert.Equal(t, filepath.Join(directory, "2026-12-27-reject-short-tokens.md"), first.File)
	second := sample()
	second.Written = second.Written.Add(time.Hour)
	require.NoError(t, Save(directory, &second))
	assert.Equal(t, filepath.Join(directory, "2026-12-27-reject-short-tokens-2.md"), second.File, "never over another")
	require.NoError(t, os.WriteFile(filepath.Join(directory, "notes.md"), []byte("# Notes\n"), 0o644))

	require.NoError(t, SetStatus(first.File, Done))
	found, problems := List(directory)
	require.Len(t, found, 2)
	assert.Len(t, problems, 1, "notes.md is not a request")
	assert.Equal(t, second.File, found[0].File, "newest first")
	assert.Equal(t, Done, found[1].Status)
	data, err := os.ReadFile(first.File)
	require.NoError(t, err)
	assert.Equal(t, strings.Replace(Markdown(first), "Status: open", "Status: done", 1), string(data), "the rest as it was")

	none, problems := List(filepath.Join(t.TempDir(), "missing"))
	assert.Empty(t, none)
	assert.Empty(t, problems)
}
