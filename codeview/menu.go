package codeview

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/code"

	"github.com/wolfgarnet/codegrasp/review"
)

// MenuItem is one entry of the context menu.
type MenuItem struct {
	Label string
	// Hint is a key that does the same, shown dim on the right.
	Hint   string
	Action func()
	// Separator draws a line instead of an entry, between groups.
	Separator bool
}

// Target is what a context menu was opened on.
type Target struct {
	File *review.File
	// Line is the index into File.Diff.Lines under the mouse, or -1.
	Line int
	// Change is the change at that line, or -1.
	Change int
	// Selection is the selected text, when the menu was opened inside it.
	Selection string
	// Identifier is the place under the mouse as navigation asks for it,
	// when HasIdentifier: the app finds out whether an identifier is there.
	Identifier    Request
	HasIdentifier bool
	// Annotation is the key of the annotation right-clicked, or "".
	Annotation string
	// RangeNote is the index in File.Placed of the note on selected lines
	// right-clicked, when HasRangeNote.
	RangeNote    int
	HasRangeNote bool
	// OldNote is the index in File.Old of the note right-clicked, when
	// HasOldNote.
	OldNote    int
	HasOldNote bool
}

// menu is the open context menu, drawn over the code.
type menu struct {
	items []MenuItem
	// at is where it opens, before flipping to stay in the view.
	at       image.Point
	selected int
	// pressed is set while the right button that opened it is still down.
	// Its release picks an entry only if the mouse moved onto one, as in a
	// press, drag and release.
	pressed bool
}

// menuGeometry is where a menu's entries are on screen.
type menuGeometry struct {
	rect    image.Rectangle
	entries []image.Rectangle
}

// MenuOpen says whether a context menu is open, for the app's Escape.
func (view *CodeView) MenuOpen() bool { return view.menu != nil }

// OpenMenuAt opens a menu of items at a point, for a right-click outside
// the view, such as on a panel under it. The menu stays inside the view, so
// a point below it opens the menu at its bottom edge. The right button is
// taken as held, as for a right-click on the code.
func (view *CodeView) OpenMenuAt(items []MenuItem, at image.Point) {
	if len(items) == 0 {
		return
	}
	bounds := view.widget.Rect
	at.X = min(max(at.X, bounds.Min.X), bounds.Max.X)
	at.Y = min(max(at.Y, bounds.Min.Y), bounds.Max.Y)
	view.menu = &menu{items: items, at: at, pressed: true}
	view.menu.selected = view.menu.next(-1, 1)
}

// CloseMenu closes the context menu.
func (view *CodeView) CloseMenu() { view.menu = nil }

// SetChecked checks or unchecks a change of the file on show.
func (view *CodeView) SetChecked(change int, checked bool) {
	if view.file != nil && change >= 0 && change < len(view.file.Changes) {
		view.setChecked(change, checked)
	}
}

// openMenu asks the app for the entries for a target and opens them at a
// point. A change right-clicked comes into focus, as a click would bring it.
func (view *CodeView) openMenu(target Target, at image.Point, pressed bool) {
	if view.OnContextMenu == nil {
		return
	}
	if target.Change >= 0 {
		view.code.SetChange(target.Change)
	}
	items := view.OnContextMenu(target)
	if len(items) == 0 {
		return
	}
	view.menu = &menu{items: items, at: at, pressed: pressed}
	view.menu.selected = view.menu.next(-1, 1)
}

// targetOf is what a menu opened at a spot of the code is about.
func (view *CodeView) targetOf(spot code.Spot) Target {
	target := Target{File: view.file, Line: view.indexOf(spot.Side, spot.Line), Change: view.changeOf(spot)}
	if view.HasSelection() {
		target.Selection = spot.Selected
	}
	if spot.Named {
		target.Identifier, target.HasIdentifier = view.requestOf(spot.Name)
	}
	switch kind, index := noteOf(spot.Note); kind {
	case rangeNote:
		target.RangeNote, target.HasRangeNote = index, true
	case oldNote:
		target.OldNote, target.HasOldNote = index, true
	case "":
		target.Annotation = spot.Note
	}
	return target
}

func abs(value int) int { return max(value, -value) }

// handleMenuKey opens the menu on Shift+F10 or the menu key for the change in
// focus. On a right press the code tells of what is there.
func (view *CodeView) handleMenuKey() {
	if view.Suspended {
		return
	}
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	if inpututil.IsKeyJustPressed(ebiten.KeyContextMenu) || (shift && inpututil.IsKeyJustPressed(ebiten.KeyF10)) {
		view.openMenuOnChange()
	}
}

// openMenuOnChange opens the menu under the first line of the change in
// focus, or at the top when that is out of sight.
func (view *CodeView) openMenuOnChange() {
	current := view.Current()
	if current < 0 {
		view.Notices.Notify("Put a change in focus (n) for its menu")
		return
	}
	first := view.file.Changes[current].First
	body := view.layout().body
	at := body.Min
	if row, shown := view.code.Where(view.sideOf(first)); shown {
		at = image.Pt(row.Min.X, min(row.Max.Y, body.Max.Y-1))
	}
	at.X += int(16 * view.characterWidth)
	view.openMenu(Target{File: view.file, Line: first, Change: current}, at, false)
}

// handleMenu gives the open menu the mouse and keys. It reports whether the
// menu took them, so the view does nothing else this tick.
func (view *CodeView) handleMenu() bool {
	open := view.menu
	if open == nil {
		return false
	}
	geometry := view.menuGeometry()
	cursor := image.Pt(ebiten.CursorPosition())
	if open.pressed && !ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) {
		open.pressed = false
		if moved := cursor.Sub(open.at); max(abs(moved.X), abs(moved.Y)) > int(4*view.scale) {
			for index, entry := range geometry.entries {
				if cursor.In(entry) {
					view.runMenuItem(index)
				}
			}
		}
		return true
	}
	for index, entry := range geometry.entries {
		if cursor.In(entry) && !open.items[index].Separator {
			open.selected = index
		}
	}
	_, wheel := ebiten.Wheel()
	switch {
	case repeating(ebiten.KeyArrowDown):
		open.selected = open.next(open.selected, 1)
	case repeating(ebiten.KeyArrowUp):
		open.selected = open.next(open.selected, -1)
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		view.runMenuItem(open.selected)
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft):
		if !cursor.In(geometry.rect) {
			view.menu = nil // the click only closes it
			break
		}
		for index, entry := range geometry.entries {
			if cursor.In(entry) {
				view.runMenuItem(index)
			}
		}
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight), wheel != 0:
		view.menu = nil
	}
	return true
}

// runMenuItem closes the menu, then runs the entry, so an entry that opens
// a panel or the note editor finds the menu gone.
func (view *CodeView) runMenuItem(index int) {
	open := view.menu
	if open == nil || index < 0 || index >= len(open.items) || open.items[index].Separator {
		return
	}
	view.menu = nil
	if action := open.items[index].Action; action != nil {
		action()
	}
}

// next is the entry after (or before) index in a direction, skipping
// separators and wrapping.
func (open *menu) next(index int, direction int) int {
	count := len(open.items)
	for step := 1; step <= count; step++ {
		candidate := ((index+direction*step)%count + count) % count
		if !open.items[candidate].Separator {
			return candidate
		}
	}
	return index
}

// menuGeometry lays the menu out at its point, flipped left or up to stay
// inside the view.
func (view *CodeView) menuGeometry() menuGeometry {
	open := view.menu
	padding := int(8 * view.scale)
	rowHeight := int(view.lineHeight * 1.35)
	separatorHeight := int(view.lineHeight * 0.6)
	labelWidth, hintWidth := 0.0, 0.0
	height := 2 * int(4*view.scale)
	for _, item := range open.items {
		if item.Separator {
			height += separatorHeight
			continue
		}
		labelWidth = math.Max(labelWidth, text.Advance(item.Label, view.face))
		hintWidth = math.Max(hintWidth, text.Advance(item.Hint, view.face))
		height += rowHeight
	}
	width := int(labelWidth) + 2*padding
	if hintWidth > 0 {
		width += int(hintWidth) + 3*padding
	}

	bounds := view.widget.Rect
	x, y := open.at.X, open.at.Y
	if x+width > bounds.Max.X {
		x = max(bounds.Min.X, x-width)
	}
	if y+height > bounds.Max.Y {
		y = max(bounds.Min.Y, y-height)
	}
	geometry := menuGeometry{rect: image.Rect(x, y, x+width, y+height)}
	top := y + int(4*view.scale)
	for _, item := range open.items {
		size := rowHeight
		if item.Separator {
			size = separatorHeight
		}
		geometry.entries = append(geometry.entries, image.Rect(x, top, x+width, top+size))
		top += size
	}
	return geometry
}

// drawMenu draws the open menu over everything.
func (view *CodeView) drawMenu(screen *ebiten.Image) {
	open := view.menu
	if open == nil {
		return
	}
	theme := view.theme
	geometry := view.menuGeometry()
	border := max(1, int(view.scale))
	fill(screen, geometry.rect, theme.TickChecked)
	fill(screen, geometry.rect.Inset(border), theme.HeaderBackground)
	padding := 8 * view.scale
	for index, item := range open.items {
		entry := geometry.entries[index]
		if item.Separator {
			middle := (entry.Min.Y + entry.Max.Y) / 2
			fill(screen, image.Rect(entry.Min.X+int(padding), middle, entry.Max.X-int(padding), middle+border), theme.TickChecked)
			continue
		}
		if index == open.selected {
			fill(screen, entry.Inset(border), theme.NoteBackground)
		}
		top := float64(entry.Min.Y) + (float64(entry.Dy())-view.lineHeight)/2
		view.drawText(screen, item.Label, float64(entry.Min.X)+padding, top, theme.Text, text.AlignStart)
		if item.Hint != "" {
			view.drawText(screen, item.Hint, float64(entry.Max.X)-padding, top, theme.Dim, text.AlignEnd)
		}
	}
}
