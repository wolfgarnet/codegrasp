package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/notice"

	"github.com/wolfgarnet/codegrasp/review"
)

func TestAskingToNavigate(t *testing.T) {
	view := wideView(t, "-+.")
	view.file.Diff.Lines[1].Text = "\tcall(x)"
	view.Refresh()
	view.OnHover = func(Request) (int, int, bool) { return 1, 4, true }
	var asked []Request
	view.OnNavigate = func(request Request) { asked = append(asked, request) }

	require.True(t, view.code.Follow(pointOnLine(t, view, 1), true))
	assert.Equal(t, []Request{{Path: "x.txt", Line: 1, Column: 1, References: true}}, asked, "the new line number, and bytes past the tab")
	assert.Empty(t, view.Notices.Notice())

	require.True(t, view.code.Follow(pointOnLine(t, view, 0), false))
	assert.Len(t, asked, 1, "a removed line is in no file on disk")
	assert.NotEmpty(t, view.Notices.Notice(), "and the view says so")
}

func TestAskingToNavigateFromEachPane(t *testing.T) {
	view := wideView(t, ".-+.")
	view.SetSplit(true)
	require.True(t, view.code.SplitShown())
	var asked []int
	view.OnNavigate = func(request Request) { asked = append(asked, request.Line) }

	view.code.Follow(pointOnLine(t, view, 2), false)
	assert.Equal(t, []int{2}, asked, "the right pane is the file as it is now")
	view.code.Follow(pointOnLine(t, view, 1), false)
	assert.Len(t, asked, 1, "the left one shows the removed line")
	assert.NotEmpty(t, view.Notices.Notice())

	view.Notices = &notice.Board{}
	view.code.Follow(pointOnSide(t, view, diff.Old, 0), false)
	assert.Equal(t, []int{2, 1}, asked, "an unchanged line navigates from the left pane too")
	assert.Empty(t, view.Notices.Notice())
}

func TestHoveringAsksTheHost(t *testing.T) {
	view := wideView(t, "+-")
	view.file.Diff.Lines[0].Text = "foo(bar)"
	view.Refresh()
	var asked []Request
	view.OnHover = func(request Request) (int, int, bool) {
		asked = append(asked, request)
		return 0, 3, request.Column < 3
	}
	assert.True(t, view.code.Hover(pointOnLine(t, view, 0), true, false))
	assert.False(t, view.code.Hover(pointOnLine(t, view, 1), true, false), "a removed line leads nowhere")
	assert.Equal(t, []Request{{Path: "x.txt", Line: 1}}, asked, "and isn't asked about")
	assert.Empty(t, view.Notices.Notice(), "hovering never shows the removed-line message")
	view.OnHover = nil
	assert.False(t, view.code.Hover(pointOnLine(t, view, 0), true, true))
}

func TestShowReviewLineOpensTheFoldAndMarks(t *testing.T) {
	view := newTestView(t, "+....................", "+")
	view.SetLocation(image.Rect(0, 0, 800, 400))
	view.ShowFile(1)

	view.ShowReviewLine(0, 16, 0, 1)

	assert.Equal(t, 0, view.FileIndex())
	_, shown := view.code.Where(diff.New, 15)
	assert.True(t, shown, "the fold holding the line is opened, and the line in view")
	mark, ok := view.code.Marked()
	assert.True(t, ok)
	assert.Equal(t, code.Piece{Line: 15, End: 1}, mark)
	assert.NotEmpty(t, view.review.Files[0].Expanded, "the file keeps the fold open")
}

func TestShowReviewIndex(t *testing.T) {
	view := wideView(t, "+", ".-+")
	view.ShowReviewIndex(1, 1)
	assert.Equal(t, 1, view.FileIndex())
	mark, ok := view.code.Marked()
	assert.True(t, ok)
	assert.Equal(t, code.Piece{Side: diff.Old, Line: 1}, mark, "a removed line, whole")
	view.ShowReviewIndex(1, 9)
	assert.Equal(t, 1, view.FileIndex(), "no such line: the file alone")
}

func TestSourceFileAndBack(t *testing.T) {
	view := newTestView(t, "+.+", "+")
	view.SetLocation(image.Rect(0, 0, 800, 400))
	view.code.GoToChange(1)
	before := view.Place()

	source := review.Source("lib/other.go", "package lib\n\nfunc Other() {}\n")
	require.Len(t, source.Diff.Lines, 3, "the final newline makes no empty line")
	view.ShowSourceLine(source, 3, 5, 5)

	assert.True(t, view.InSource())
	assert.Equal(t, -1, view.FileIndex())
	assert.False(t, view.code.Folded())
	mark, _ := view.code.Marked()
	assert.Equal(t, code.Piece{Line: 2, Start: 5, End: 10}, mark)

	view.Restore(before)
	assert.False(t, view.InSource())
	assert.Equal(t, 0, view.FileIndex())
	assert.Equal(t, 1, view.Current(), "the change in focus comes back")

	view.ShowSource(source)
	view.step(1, false)
	assert.False(t, view.InSource(), "a review key returns to the review")
	assert.Equal(t, position{1, 0}, position{view.FileIndex(), view.Current()},
		"and acts from where the reviewer left it: the change after change 1")
}

func TestRestoreClampsAFileGoneAfterReload(t *testing.T) {
	view := newTestView(t, "+", "+", "+")
	view.ShowFile(2)
	place := view.Place()
	view.SetReview(review.New([]*diff.File{fileFrom("+").Diff}))

	view.Restore(place)

	assert.Equal(t, 0, view.FileIndex())
}

func TestPlaceRemembersTheClickedIdentifier(t *testing.T) {
	view := wideView(t, "..+..", "+")
	view.OnHover = func(request Request) (int, int, bool) { return request.Column, 1, true }
	var place Place
	view.OnNavigate = func(Request) { place = view.Place() }
	view.code.Follow(pointOnLine(t, view, 2), false)

	view.ShowReviewLine(1, 1, 0, 1)
	view.Restore(place)
	mark, ok := view.code.Marked()
	assert.True(t, ok)
	assert.Equal(t, code.Piece{Line: 2, End: 1}, mark, "marked again on return")
}

func TestFoldsStayWithTheirFile(t *testing.T) {
	view := newTestView(t, "+....................", "+....................")
	view.SetLocation(image.Rect(0, 0, 800, 400))
	place := view.Place()
	view.ToggleAllFolds()
	require.False(t, view.code.Folded())
	view.ShowFile(1)
	assert.True(t, view.code.Folded(), "another file's are its own")
	view.ShowFile(0)
	assert.False(t, view.code.Folded(), "opened before")
	view.Restore(place)
	assert.False(t, view.code.Folded(), "going back closes none")
	view.ToggleAllFolds()
	assert.True(t, view.code.Folded())
	assert.Empty(t, view.file.Expanded)
}
