package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFocusLine(t *testing.T) {
	view := newTestView(t, ".....")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	lines := view.file.Diff.Lines
	assert.Equal(t, view.TopLine(), view.FocusLine(), "nothing else: the top line")

	view.markLine(view.rowOfLine(2), false)
	assert.Equal(t, lines[2].New, view.FocusLine(), "the marked line")

	view.revealNewLine(lines[4].New, 0, 0)
	assert.Equal(t, lines[4].New, view.FocusLine(), "the line gone to, newer than the mark")

	view.mouseRow = view.rowOfLine(1)
	assert.Equal(t, lines[1].New, view.FocusLine(), "the line under the mouse first")
}
