package codeview

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
)

// styledFace is the view's face in a style, at the view's size.
func (view *CodeView) styledFace(style look.Style) *text.GoTextFace {
	if style == 0 {
		return view.face
	}
	if face, ok := view.styledFaces[style]; ok {
		return face
	}
	face, err := fonts.Face(style, view.face.Size)
	if err != nil {
		return view.face // built in, so never; plain still draws
	}
	if view.styledFaces == nil {
		view.styledFaces = map[look.Style]*text.GoTextFace{}
	}
	view.styledFaces[style] = face
	return face
}

// SetFace draws the code in another face, as when zoomed: it is measured
// again, and the styles made again at its size. The scroll counts rows,
// so the line at the top stays there; the marked line, when on show,
// stays in view.
func (view *CodeView) SetFace(face *text.GoTextFace) {
	if face == nil || face == view.face {
		return
	}
	marked := view.markedRow()
	view.face, view.styledFaces = face, nil
	view.measure()
	view.scrollTarget = view.clampScroll(view.scrollTarget)
	view.scroll = view.clampScroll(view.scroll)
	if marked >= 0 {
		visible := math.Floor(view.visibleRows())
		top := view.scrollTarget
		switch {
		case float64(marked) < top:
			top = float64(marked)
		case float64(marked) >= top+visible:
			top = float64(marked) - visible + 1
		}
		view.scrollTarget = view.clampScroll(top)
		view.scroll = view.scrollTarget
	}
}

// Face is the face the code is drawn in.
func (view *CodeView) Face() *text.GoTextFace { return view.face }

// measure works out the sizes the view draws by from its face: a
// character's width, a row's height, and where text sits in a row.
func (view *CodeView) measure() {
	view.characterWidth = text.Advance("0", view.face)
	view.lineHeight = math.Round(view.face.Size * 1.5)
	metrics := view.face.Metrics()
	view.textOffset = math.Round((view.lineHeight - (metrics.HAscent + metrics.HDescent)) / 2)
}
