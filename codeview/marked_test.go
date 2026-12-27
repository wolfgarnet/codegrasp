package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShiftClickSelectsFromTheMarkedLine(t *testing.T) {
	tests := []struct {
		name    string
		marked  int
		clicked int
		first   int
		last    int
	}{
		{"down", 1, 3, 1, 3},
		{"up", 3, 1, 1, 3},
		{"the same line", 2, 2, 2, 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			view := newTestView(t, ".+.+.")
			view.SetLocation(image.Rect(0, 0, 800, 600))
			row := func(line int) int { return view.rowOfLine(line) }
			assert.False(t, view.selectToMarked(row(test.clicked)), "nothing marked: a plain click")

			view.markLine(row(test.marked), false)
			require.True(t, view.HasMarkedLine())
			assert.True(t, view.marked.shows(view, row(test.marked)))
			assert.False(t, view.marked.shows(view, row(test.clicked)) && test.clicked != test.marked)

			require.True(t, view.selectToMarked(row(test.clicked)))
			first, last, _, ok := view.SelectedLines()
			require.True(t, ok)
			assert.Equal(t, []int{test.first, test.last}, []int{first, last})
			lines := view.file.Diff.Lines
			assert.Equal(t, lines[test.first].Text, view.SelectedText()[:len(lines[test.first].Text)], "whole lines")
			assert.True(t, view.HasMarkedLine(), "the mark stays, to select from again")
		})
	}
}

func TestMarkedLineBelongsToItsFile(t *testing.T) {
	view := newTestView(t, ".+.", "+.")
	view.markLine(view.rowOfLine(1), false)
	view.ShowFile(1)
	assert.False(t, view.HasMarkedLine(), "another file's line")
	assert.False(t, view.selectToMarked(0))
	view.ShowFile(0)
	assert.True(t, view.HasMarkedLine())
	view.ClearMarkedLine()
	assert.False(t, view.HasMarkedLine())

	view.markLine(-1, false)
	assert.False(t, view.HasMarkedLine(), "only a line of code is marked")
}
