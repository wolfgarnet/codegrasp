package codeview

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"
)

func TestSelectedLines(t *testing.T) {
	view := wideView(t, ".-+..")

	selectText(view, 0, 0, 1, 1)
	first, last, old, ok := view.SelectedLines()
	require.True(t, ok)
	assert.Equal(t, []int{0, 2}, []int{first, last})
	assert.False(t, old, "begun on a line of both: the new side")
	assert.Equal(t, ".\n+", view.SelectedText())

	selectText(view, 1, 0, 2, 0)
	first, last, _, ok = view.SelectedLines()
	require.True(t, ok)
	assert.Equal(t, []int{2, 2}, []int{first, last}, "ending at a line's start leaves it out")

	selectLines(view, diff.Old, 1, 2)
	first, last, old, ok = view.SelectedLines()
	require.True(t, ok)
	assert.Equal(t, []int{1, 3}, []int{first, last})
	assert.True(t, old, "begun on a removed line: the old side")

	view.ClearSelection()
	_, _, _, ok = view.SelectedLines()
	assert.False(t, ok)
}

func TestShiftPressSelectsFromTheMarkedLine(t *testing.T) {
	view := wideView(t, ".+.+.")
	assert.False(t, view.HasMarkedLine())
	view.code.Press(pointOnLine(t, view, 1), false)
	assert.True(t, view.HasMarkedLine())
	assert.False(t, view.HasSelection(), "a press alone selects nothing")
	assert.Empty(t, view.SelectedText())

	view.code.Press(pointOnLine(t, view, 3), true)
	assert.Equal(t, "+\n.\n+", view.SelectedText(), "whole lines")
	view.code.Press(pointOnLine(t, view, 0), true)
	assert.Equal(t, ".\n+", view.SelectedText(), "from the same line again")
}

func TestMarkedLineBelongsToItsFile(t *testing.T) {
	view := wideView(t, ".+.", "+.")
	view.code.Press(pointOnLine(t, view, 1), false)
	view.ShowFile(1)
	assert.False(t, view.HasMarkedLine(), "another file's line")
	view.ShowFile(0)
	assert.True(t, view.HasMarkedLine())
	assert.Equal(t, 2, view.FocusLine())
	view.ClearMarkedLine()
	assert.False(t, view.HasMarkedLine())
	view.ShowFile(1)
	view.ShowFile(0)
	assert.False(t, view.HasMarkedLine())
}

func TestChangeText(t *testing.T) {
	lines := []diff.Line{
		{Kind: diff.Removed, Text: "old"},
		{Kind: diff.Added, Text: "new"},
		{Kind: diff.Added, Text: "more"},
		{Kind: diff.Removed, Text: "gone"},
	}
	assert.Equal(t, "new\nmore", ChangeText(lines, 0, 2), "a replacement copies its new lines")
	assert.Equal(t, "gone", ChangeText(lines, 3, 3), "a removal copies what it removed")
}
