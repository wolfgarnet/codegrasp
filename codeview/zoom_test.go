package codeview

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// zoomedView is a view of a hundred added lines, scrolled to row 20.
func zoomedView(t *testing.T) *CodeView {
	t.Helper()
	view := newTestView(t, strings.Repeat("+", 100))
	view.SetLocation(image.Rect(0, 0, 800, 400))
	view.scroll, view.scrollTarget = 20, 20
	return view
}

func larger(view *CodeView, size float64) *text.GoTextFace {
	grown := *view.Face()
	grown.Size = size
	return &grown
}

func TestSetFace(t *testing.T) {
	t.Run("measured again, the top line kept", func(t *testing.T) {
		view := zoomedView(t)
		width, height := view.characterWidth, view.lineHeight
		bold := view.styledFace(1)
		view.SetFace(larger(view, 28))
		assert.InDelta(t, 2*width, view.characterWidth, 0.5)
		assert.InDelta(t, 2*height, view.lineHeight, 1)
		assert.Equal(t, 20.0, view.scroll, "the scroll counts rows")
		assert.Equal(t, 28.0, view.styledFace(1).Size, "styles made again at the size")
		assert.NotSame(t, bold, view.styledFace(1))
	})
	t.Run("the marked line kept in view", func(t *testing.T) {
		view := zoomedView(t)
		visible := math.Floor(view.visibleRows())
		marked := 20 + int(visible) - 2 // near the bottom
		view.markLine(marked, false)
		require.Equal(t, marked, view.markedRow())
		view.SetFace(larger(view, 28))
		top := view.scrollTarget
		assert.GreaterOrEqual(t, float64(marked), top)
		assert.Less(t, float64(marked), top+math.Floor(view.visibleRows()), "still on show")
		assert.Equal(t, view.scrollTarget, view.scroll, "at once, not sliding there")
	})
	t.Run("smaller, near the end: the scroll clamped", func(t *testing.T) {
		view := zoomedView(t)
		view.scroll, view.scrollTarget = 95, 95
		view.SetFace(larger(view, 7))
		assert.LessOrEqual(t, view.scroll, view.clampScroll(1e9))
	})
	t.Run("the same face, or none, changes nothing", func(t *testing.T) {
		view := zoomedView(t)
		face := view.Face()
		view.SetFace(face)
		view.SetFace(nil)
		assert.Same(t, face, view.Face())
	})
}
