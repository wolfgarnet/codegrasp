package codeview

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe/diff"
)

func TestFocusLine(t *testing.T) {
	view := wideView(t, "......")
	assert.Equal(t, view.TopLine(), view.FocusLine(), "nothing else: the top line")

	selectLines(view, diff.New, 2, 2)
	assert.Equal(t, 3, view.FocusLine(), "the marked line")

	view.revealNewLine(5, 0, 0)
	assert.Equal(t, 5, view.FocusLine(), "the line gone to, newer than the mark")

	view.mouse = pointOnLine(t, view, 1)
	assert.Equal(t, 2, view.FocusLine(), "the line under the mouse first")
}
