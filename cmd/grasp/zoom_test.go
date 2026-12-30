package main

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/markdown/document"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/codegrasp/store"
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

func TestPaneZooms(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	code := application.view.Face().Size
	size := func(face *text.Face) float64 { return (*face).(*text.GoTextFace).Size }
	left, below := size(application.leftFace()), size(application.belowFace())
	character := application.listCharacter

	application.leftZoom.Step(2)
	assert.InDelta(t, 1.2*left, size(application.leftFace()), 0.001, "the left pane larger")
	assert.Greater(t, application.listCharacter, character, "the list measured again")
	assert.Equal(t, "List 120%", application.notices.Notice())
	assert.Equal(t, below, size(application.belowFace()), "the panel below as it was")
	assert.Equal(t, code, application.view.Face().Size, "the code as it was")

	application.belowZoom.Step(-3)
	assert.InDelta(t, 0.7*below, size(application.belowFace()), 0.001)
	assert.Equal(t, "Panel 70%", application.notices.Notice())
	assert.InDelta(t, 1.2*left, size(application.leftFace()), 0.001, "the left pane kept")
}

func TestZoomAt(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.left.SetLocation(image.Rect(0, 0, 100, 400))
	application.view.SetLocation(image.Rect(100, 0, 500, 300))
	application.below.SetLocation(image.Rect(100, 300, 500, 400))
	tests := []struct {
		name    string
		point   image.Point
		outside bool
		zoom    *widgets.Zoom
	}{
		{"the left pane", image.Pt(50, 50), false, application.leftZoom},
		{"the code", image.Pt(200, 100), false, application.codeZoom},
		{"the panel below", image.Pt(200, 350), false, application.belowZoom},
		{"out of the window: the code", image.Pt(-5, -5), true, application.codeZoom},
		{"nothing there", image.Pt(600, 600), false, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			zoom, wheel := application.zoomAt(test.point, test.outside)
			assert.Same(t, test.zoom, zoom)
			assert.Equal(t, test.zoom != nil && !test.outside, wheel)
		})
	}

	t.Run("Markdown in the code's place, a diagram's wheel its own", func(t *testing.T) {
		rendered := &renderedMarkdown{document: document.New(application.markdownZoom.Kit()), on: true}
		application.rendered = rendered
		rendered.document.SetText("Text.\n\n```mermaid\ngraph LR\n  a --> b\n```\n\nMore text.")
		ui := &ebitenui.UI{Container: widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: 100}),
		)))}
		ui.Container.AddChild(rendered.document)
		ui.Container.SetLocation(image.Rect(0, 0, 500, 300))
		screen := ebiten.NewImage(500, 300)
		for range 4 {
			ui.Draw(screen)
			ui.Update()
		}
		var overDiagram, overText bool
		for y := 0; y < 300; y += 5 {
			point := image.Pt(300, y)
			zoom, wheel := application.zoomAt(point, false)
			if !point.In(rendered.document.GetWidget().Rect) {
				continue
			}
			assert.Same(t, application.markdownZoom, zoom)
			if rendered.document.DiagramAt(point) {
				overDiagram = true
				assert.False(t, wheel, "over the diagram, the diagram zooms")
			} else {
				overText = true
				assert.True(t, wheel, "elsewhere the text")
			}
		}
		assert.True(t, overDiagram, "a diagram drawn")
		assert.True(t, overText)
		zoom, _ := application.zoomAt(image.Pt(-5, -5), true)
		assert.Same(t, application.markdownZoom, zoom, "out of the window: the Markdown")
	})
}

func TestZoomsKept(t *testing.T) {
	path := store.ZoomsPath(t.TempDir())
	require.NoError(t, store.WriteZooms(path, store.Zooms{"code": 1.5, "list": 0.8, "markdown": 9}))

	application := groupsApp(t, t.TempDir(), echoAgent)
	base := application.view.Face().Size
	require.NoError(t, application.restoreZooms(path))
	assert.InDelta(t, 1.5*base, application.view.Face().Size, 0.001, "the code as it was left")
	assert.Equal(t, 0.8, application.leftZoom.Factor())
	assert.Equal(t, 1.0, application.belowZoom.Factor(), "one not kept at 100%")
	assert.Equal(t, 3.0, application.markdownZoom.Factor(), "kept within the bounds")
	assert.Empty(t, application.notices.Notice(), "put back quietly")

	application.belowZoom.Step(2)
	zooms, err := store.ReadZooms(path)
	require.NoError(t, err)
	assert.Equal(t, store.Zooms{"code": 1.5, "list": 0.8, "panel": 1.2, "markdown": 3}, zooms, "each change kept")

	t.Run("a file that can't be read: 100%, and said", func(t *testing.T) {
		broken := store.ZoomsPath(t.TempDir())
		require.NoError(t, os.MkdirAll(filepath.Dir(broken), 0o755))
		require.NoError(t, os.WriteFile(broken, []byte("{"), 0o644))
		application := groupsApp(t, t.TempDir(), echoAgent)
		assert.Error(t, application.restoreZooms(broken))
		assert.Equal(t, 1.0, application.codeZoom.Factor())
	})
	t.Run("no folder: nothing kept", func(t *testing.T) {
		application := groupsApp(t, t.TempDir(), echoAgent)
		require.NoError(t, application.restoreZooms(""))
		application.codeZoom.Step(1)
		assert.Equal(t, "Code 110%", application.notices.Notice())
	})
}
