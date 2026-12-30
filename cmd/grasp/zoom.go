package main

import (
	"fmt"
	"image"
	"math"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/codegrasp/store"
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
		app.zoomed("Code", factor)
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
		app.zoomed(name, factor)
	}
	return zoom
}

// zoomed says a pane's new size, by its name, and keeps the zooms; not
// while they are put back at the start.
func (app *app) zoomed(name string, factor float64) {
	if app.restoringZooms {
		return
	}
	app.notices.Notify(fmt.Sprintf("%s %.0f%%", name, factor*100))
	app.saveZooms()
}

// paneZooms are the zooms by the names they are kept under.
func (app *app) paneZooms() map[string]*widgets.Zoom {
	return map[string]*widgets.Zoom{
		"code": app.codeZoom, "list": app.leftZoom, "panel": app.belowZoom, "markdown": app.markdownZoom,
	}
}

// restoreZooms puts back the zooms kept at path, quietly; "" keeps
// none. A file that can't be read leaves every pane at 100%, and the
// problem is given to say.
func (app *app) restoreZooms(path string) error {
	app.zoomsPath = path
	if path == "" {
		return nil
	}
	kept, err := store.ReadZooms(path)
	app.restoringZooms = true
	defer func() { app.restoringZooms = false }()
	for name, zoom := range app.paneZooms() {
		if factor, ok := kept[name]; ok && zoom != nil {
			zoom.Set(factor)
		}
	}
	return err
}

// saveZooms keeps every pane's zoom for the next start. A failure is
// said once: the zoom still works, only not kept.
func (app *app) saveZooms() {
	if app.zoomsPath == "" {
		return
	}
	zooms := store.Zooms{}
	for name, zoom := range app.paneZooms() {
		if zoom != nil {
			// Rounded, as steps add up to 1.2000000000000002.
			zooms[name] = math.Round(zoom.Factor()*100) / 100
		}
	}
	if err := store.WriteZooms(app.zoomsPath, zooms); err != nil && !app.zoomsUnsaved {
		app.zoomsUnsaved = true
		app.notices.SetProblem(err.Error() + " (the text sizes won't be kept)")
	}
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
