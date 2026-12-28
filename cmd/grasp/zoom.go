package main

import (
	"fmt"
	"image"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/widgets"
)

// newCodeZoom is the code view's own zoom: over its face, so a change
// gives the view that face at the new size, and says it.
func (app *app) newCodeZoom(codeFace *text.GoTextFace) {
	face := text.Face(codeFace)
	app.codeZoom = widgets.NewZoom(widgets.Kit{Scale: app.scale, Text: &face})
	app.codeZoom.OnChange = func(factor float64) {
		if zoomed, ok := (*app.codeZoom.Kit().TextFace()).(*text.GoTextFace); ok {
			app.view.SetFace(zoomed)
		}
		app.notices.Notify(fmt.Sprintf("Code %.0f%%", factor*100))
	}
}

// newPaneZooms are the other panes' zooms, over the app's kit.
func (app *app) newPaneZooms() {
	app.leftZoom = app.newPaneZoom("List", func() {
		app.listCharacter = text.Advance("x", *app.leftFace())
	})
	app.belowZoom = app.newPaneZoom("Panel", app.refreshTexts)
	app.markdownZoom = app.newPaneZoom("Markdown", nil)
}

// newPaneZoom is a pane's zoom, which says its size by the pane's name;
// changed, when set, puts right what the pane measured itself.
func (app *app) newPaneZoom(name string, changed func()) *widgets.Zoom {
	zoom := widgets.NewZoom(app.kit)
	zoom.OnChange = func(factor float64) {
		if changed != nil {
			changed()
		}
		app.notices.Notify(fmt.Sprintf("%s %.0f%%", name, factor*100))
	}
	return zoom
}

// leftKit and leftFace are what the left pane is built with: its zoom's.
func (app *app) leftKit() widgets.Kit  { return app.leftZoom.Kit() }
func (app *app) leftFace() *text.Face  { return app.leftZoom.Kit().TextFace() }
func (app *app) belowKit() widgets.Kit { return app.belowZoom.Kit() }
func (app *app) belowFace() *text.Face { return app.belowZoom.Kit().TextFace() }

// zoomPanes zooms the pane under the mouse by Ctrl+wheel and Ctrl+= − 0;
// with the mouse out of the window, by the keys, the code or the
// Markdown in its place. Something floating over a pane, a menu or a
// tooltip, takes the mouse there.
func (app *app) zoomPanes() {
	point := image.Pt(ebiten.CursorPosition())
	if app.window.Covered(point) {
		return
	}
	outside := false
	if ui := app.window.UI; ui != nil && ui.Container != nil {
		outside = !point.In(ui.Container.GetWidget().Rect)
	}
	zoom, wheel := app.zoomAt(point, outside)
	if zoom == nil {
		return
	}
	zoom.Keys()
	if wheel {
		zoom.Wheel()
	}
}

// zoomAt is the zoom of the pane at a point, and whether the wheel zooms
// it there: over a diagram the wheel is the diagram's own zoom.
func (app *app) zoomAt(point image.Point, outside bool) (*widgets.Zoom, bool) {
	within := func(part widget.PreferredSizeLocateableWidget) bool {
		return part != nil && point.In(part.GetWidget().Rect)
	}
	switch {
	case outside && app.codeShown():
		return app.codeZoom, false
	case outside:
		return app.markdownZoom, false
	case within(app.left):
		return app.leftZoom, true
	case within(app.below):
		diagram := app.asker != nil && app.asker.document.DiagramAt(point)
		return app.belowZoom, !diagram
	case !app.codeShown() && within(app.rendered.document):
		return app.markdownZoom, !app.rendered.document.DiagramAt(point)
	case app.codeShown() && within(app.view):
		return app.codeZoom, true
	}
	return nil, false
}

// codeShown says the code view is on show, not a Markdown file rendered
// in its place.
func (app *app) codeShown() bool {
	return app.rendered == nil || !app.rendered.on
}
