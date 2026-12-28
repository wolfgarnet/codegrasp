package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCodeZoom(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	base := application.view.Face().Size
	application.codeZoom.Step(2)
	assert.InDelta(t, 1.2*base, application.view.Face().Size, 0.001, "the code drawn larger")
	assert.Equal(t, "Code 120%", application.notices.Notice())
	application.codeZoom.Step(-4)
	assert.InDelta(t, 0.8*base, application.view.Face().Size, 0.001)
	application.codeZoom.Reset()
	assert.InDelta(t, base, application.view.Face().Size, 0.001, "back to display.fontSize")
	assert.Equal(t, "Code 100%", application.notices.Notice())

	require.True(t, application.codeShown())
	application.rendered = &renderedMarkdown{on: true}
	assert.False(t, application.codeShown(), "a Markdown file rendered in its place")
	assert.NotPanics(t, application.zoomPanes, "no window yet: nothing to zoom by")
}
