package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe/diff"
)

func TestLayoutLabel(t *testing.T) {
	view := wideView(t, ".-+.")
	assert.Empty(t, view.layoutLabel())
	view.SetSplit(true)
	assert.True(t, view.code.SplitShown())
	assert.Equal(t, "split", view.layoutLabel())
	view.SetLocation(image.Rect(0, 0, 600, 400))
	assert.False(t, view.code.SplitShown())
	assert.Equal(t, "too narrow to split", view.layoutLabel())

	added := wideView(t, "++")
	added.file.Diff.Status = diff.AddedFile
	added.SetSplit(true)
	assert.False(t, added.code.SplitShown())
	assert.Empty(t, added.layoutLabel(), "plain to see; nothing to explain")
}
