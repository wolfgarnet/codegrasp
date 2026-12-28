package main

import (
	"fmt"
	"image"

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

// zoomPanes zooms the pane under the mouse by Ctrl+wheel and Ctrl+= − 0;
// with the mouse out of the window, the code. Something floating over a
// pane, a menu or a tooltip, takes the mouse there.
func (app *app) zoomPanes() {
	point := image.Pt(ebiten.CursorPosition())
	outside := false
	if ui := app.window.UI; ui != nil && ui.Container != nil {
		outside = !point.In(ui.Container.GetWidget().Rect)
	}
	if app.window.Covered(point) {
		return
	}
	if app.codeShown() && (outside || point.In(app.view.GetWidget().Rect)) {
		app.codeZoom.Keys()
		if !outside {
			app.codeZoom.Wheel()
		}
	}
}

// codeShown says the code view is on show, not a Markdown file rendered
// in its place.
func (app *app) codeShown() bool {
	return app.rendered == nil || !app.rendered.on
}
