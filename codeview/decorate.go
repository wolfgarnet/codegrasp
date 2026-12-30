package codeview

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/syntax"
)

// checkRoom is the room left of the code for the checkboxes, in letters.
const checkRoom = 4

func (view *CodeView) codeColour(kind syntax.Kind, base syntax.Kind) color.Color {
	return view.theme.Code(kind, base)
}

func (view *CodeView) codeStyle(kind syntax.Kind, base syntax.Kind) look.Style {
	return view.theme.CodeStyle(kind, base)
}

// palette is the theme's colours, as the code asks for them.
func (view *CodeView) palette() code.Palette {
	theme := &view.theme
	thread := func(label color.Color) code.NoteColours {
		return code.NoteColours{Label: label, Ground: theme.AnnotationBackground}
	}
	return code.Palette{
		Added: theme.AddedBackground, AddedWord: theme.AddedWord, AddedSign: theme.AddedMarker, AddedFaded: theme.AddedChecked,
		Removed: theme.RemovedBackground, RemovedWord: theme.RemovedWord, RemovedSign: theme.RemovedMarker, RemovedFaded: theme.RemovedChecked,
		WordText: theme.WordText, Changed: theme.ModifiedMarker, Fold: theme.FoldBackground, Faded: theme.Dimmed, Number: theme.LineNumber,
		Row: mouseTint(theme.Text), Name: tokenTint(theme.Text), Lead: theme.Hover, Mark: theme.Jump, Found: theme.MatchCurrent,
		Notes: map[code.Tone]code.NoteColours{
			code.TonePlain:   {Label: theme.Note, Ground: theme.NoteBackground},
			code.ToneTalk:    thread(theme.Fresh),
			code.ToneDone:    thread(theme.Dim),
			code.ToneWarning: thread(theme.ModifiedMarker),
			code.ToneFailure: thread(theme.RemovedMarker),
		},
	}
}

// checked says a change of the file on show is checked off.
func (view *CodeView) checked(change int) bool { return change >= 0 && view.file.Checked[change] }

// fades says a line's code is faded: its change is checked, or outside the
// group in focus.
func (view *CodeView) fades(line code.Drawn) bool {
	return view.checked(line.Change) || view.groupMark(line.Change).Outside
}

// drawBehind keeps the colour behind a change that is outside the group, but
// not checked: only its code fades.
func (view *CodeView) drawBehind(canvas *ebiten.Image, line code.Drawn) {
	if view.checked(line.Change) || !view.groupMark(line.Change).Outside {
		return
	}
	colour := view.theme.AddedBackground
	if line.Side == diff.Old {
		colour = view.theme.RemovedBackground
	}
	fill(canvas, line.Rect, colour)
}

// drawBeside draws beside a change its group's bar, and on its first row its
// checkbox, the dot that marks it fresh, and the ring of one put in the group
// by hand.
func (view *CodeView) drawBeside(canvas *ebiten.Image, line code.Drawn) {
	if line.Change < 0 {
		return
	}
	left, top, height := float64(line.Rect.Min.X), float64(line.Rect.Min.Y), float64(line.Rect.Dy())
	mark := view.groupMark(line.Change)
	if mark.Colour != nil {
		fillFloat(canvas, left+5*view.scale, top, 3*view.scale, height, mark.Colour)
	}
	if !line.Begins {
		return
	}
	view.drawCheckbox(canvas, left+10*view.scale, top, height, view.checked(line.Change))
	x, y := float32(left+4*view.scale), float32(top+height/2)
	if view.file.Fresh[line.Change] {
		vector.FillCircle(canvas, x, y, float32(math.Max(2, 3*view.scale)), view.theme.Fresh, true)
	}
	if mark.Moved && mark.Colour != nil {
		// A ring, so it shows around the fresh dot as well as alone.
		vector.StrokeCircle(canvas, x, y, float32(math.Max(3, 5*view.scale)), float32(math.Max(1, view.scale)), mark.Colour, true)
	}
}

// tick is a change beside the scrollbar, so the reviewer sees what is left:
// checked, fresh, or as what it does.
func (view *CodeView) tick(change int) color.Color {
	switch {
	case view.file.Checked[change]:
		return view.theme.TickChecked
	case view.file.Fresh[change]:
		return view.theme.Fresh
	}
	return nil
}

// groupMark is how a change shows for the group in focus; none for no
// change or no group.
func (view *CodeView) groupMark(change int) GroupMark {
	if change < 0 || view.OnGroupMark == nil || view.InSource() {
		return GroupMark{}
	}
	return view.OnGroupMark(view.file, change)
}

func (view *CodeView) drawCheckbox(destination *ebiten.Image, x float64, top float64, height float64, checked bool) {
	size := math.Round(height * 0.7)
	boxX := float32(x + (height-size)/2)
	boxY := float32(top + (height-size)/2)
	side := float32(size)
	stroke := float32(math.Max(1, 1.5*view.scale))
	if checked {
		vector.FillRect(destination, boxX, boxY, side, side, view.theme.Accent, true)
		vector.StrokeLine(destination, boxX+side*0.22, boxY+side*0.52, boxX+side*0.42, boxY+side*0.72, stroke*1.4, view.theme.CheckMark, true)
		vector.StrokeLine(destination, boxX+side*0.42, boxY+side*0.72, boxX+side*0.78, boxY+side*0.3, stroke*1.4, view.theme.CheckMark, true)
		return
	}
	vector.StrokeRect(destination, boxX, boxY, side, side, stroke, view.theme.Text, true)
}
