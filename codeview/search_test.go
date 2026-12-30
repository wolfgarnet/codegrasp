package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"
)

func TestSearchInTheView(t *testing.T) {
	// A change, then twenty unchanged lines that fold, one holding "needle".
	pattern := "+...................."
	view := newTestView(t, pattern)
	view.SetLocation(image.Rect(0, 0, 800, 400))
	view.file.Diff.Lines[1].Text = "needle one"
	view.file.Diff.Lines[15].Text = "a needle two"
	view.Refresh()
	require.True(t, view.code.Folded(), "the far lines start folded")

	view.SetSearch("needle")
	require.Len(t, view.code.Matches(), 2)
	assert.Equal(t, 1, view.match, "the first match at or after the top")

	view.StepMatch(1)
	assert.Equal(t, 2, view.match)
	_, shown := view.code.Where(diff.New, 15)
	assert.True(t, shown, "stepping to a match inside a fold opens it")

	view.StepMatch(1)
	assert.Equal(t, 1, view.match, "wraps to the first")
	view.StepMatch(-1)
	assert.Equal(t, 2, view.match, "and back")

	view.SetSearch("")
	assert.False(t, view.SearchActive())
	assert.Empty(t, view.code.Matches())
}

func TestSearchFollowsToTheNextFile(t *testing.T) {
	view := newTestView(t, "+", "+")
	view.file.Diff.Lines[0].Text = "x"
	view.Refresh()
	view.review.Files[1].Diff.Lines[0].Text = "x x"
	view.SetSearch("x")
	require.Len(t, view.code.Matches(), 1)

	view.ShowFile(1)

	assert.Len(t, view.code.Matches(), 2, "the query is searched again in the new file")
	assert.Equal(t, 0, view.match, "nothing stepped to yet")
}

func TestFindAgain(t *testing.T) {
	view := wideView(t, "+.+.+")
	for index, text := range []string{"x", "y", "x", "y", "x"} {
		view.file.Diff.Lines[index].Text = text
	}
	view.Refresh()

	view.FindAgain(1)
	assert.False(t, view.SearchActive(), "nothing searched yet: nothing to find again")

	view.SetSearch("x")
	view.StepMatch(1)
	assert.Equal(t, 2, view.match)
	view.SetSearch("") // the search is closed
	assert.False(t, view.SearchActive())

	view.FindAgain(1)
	assert.True(t, view.SearchActive(), "the last query comes back")
	assert.Equal(t, "x", view.search)
	assert.Equal(t, 1, view.match, "stepping from the top of the view")

	view.FindAgain(1)
	assert.Equal(t, 2, view.match, "with the search lit, F3 steps")
	view.FindAgain(-1)
	assert.Equal(t, 1, view.match, "and Shift+F3 steps back")

	view.SetSearch("")
	view.FindAgain(-1)
	assert.Equal(t, 3, view.match, "Shift+F3 after closing finds the last match before the top, wrapping")
}
