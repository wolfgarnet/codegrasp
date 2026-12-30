package codeview

import (
	"image"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"
)

func zoomedView(t *testing.T) *CodeView {
	t.Helper()
	view := newTestView(t, strings.Repeat("+", 100))
	view.SetLocation(image.Rect(0, 0, 800, 400))
	view.code.Reveal(60)
	return view
}

func larger(view *CodeView, size float64) *text.GoTextFace {
	grown := *view.Face()
	grown.Size = size
	return &grown
}

func TestSetFace(t *testing.T) {
	t.Run("the code and the header grow, the top line kept", func(t *testing.T) {
		view := zoomedView(t)
		width, header, top := view.characterWidth, view.layout().header.Dy(), view.TopLine()
		row, ok := view.code.Where(diff.New, top)
		require.True(t, ok)
		view.SetFace(larger(view, 28))
		assert.InDelta(t, 2*width, view.characterWidth, 0.5)
		assert.InDelta(t, 2*header, view.layout().header.Dy(), 2)
		grown, _ := view.code.Where(diff.New, top)
		assert.InDelta(t, 2*row.Dy(), grown.Dy(), 2)
		assert.Equal(t, top, view.TopLine())
	})
	t.Run("the marked line kept in view", func(t *testing.T) {
		view := zoomedView(t)
		row, _ := view.code.Where(diff.New, view.TopLine())
		marked := view.TopLine() + view.layout().body.Dy()/row.Dy() - 4 // near the bottom
		selectLines(view, diff.New, marked, marked)
		view.SetFace(larger(view, 28))
		_, shown := view.code.Where(diff.New, marked)
		assert.True(t, shown)
	})
	t.Run("the same face, or none, changes nothing", func(t *testing.T) {
		view := zoomedView(t)
		face := view.Face()
		view.SetFace(face)
		view.SetFace(nil)
		assert.Same(t, face, view.Face())
	})
}
