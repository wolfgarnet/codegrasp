package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"
)

func TestMenuNextSkipsSeparators(t *testing.T) {
	open := &menu{items: []MenuItem{{Label: "a"}, {Separator: true}, {Label: "b"}, {Label: "c"}}}
	tests := []struct {
		from      int
		direction int
		want      int
	}{
		{-1, 1, 0},
		{0, 1, 2},
		{2, -1, 0},
		{3, 1, 0},
		{0, -1, 3},
	}
	for _, test := range tests {
		assert.Equal(t, test.want, open.next(test.from, test.direction), "from %d by %d", test.from, test.direction)
	}
}

func TestTargetOf(t *testing.T) {
	view := wideView(t, "..+..")

	target := targetAt(view, pointOnLine(t, view, 2))
	assert.Equal(t, 2, target.Line)
	assert.Equal(t, 0, target.Change, "the added line is change 0")
	assert.True(t, target.HasIdentifier)
	assert.Empty(t, target.Selection)

	target = targetAt(view, pointOnLine(t, view, 0))
	assert.Equal(t, -1, target.Change, "an unchanged line is no change")

	selectLines(view, diff.New, 1, 3)
	assert.Equal(t, ".\n+\n.", targetAt(view, pointOnLine(t, view, 2)).Selection)
	assert.Empty(t, targetAt(view, pointOnLine(t, view, 0)).Selection, "outside it")
}

func TestRightPressOpensTheMenu(t *testing.T) {
	view := wideView(t, "..+..")
	var asked Target
	view.OnContextMenu = func(target Target) []MenuItem {
		asked = target
		return []MenuItem{{Label: "Explain"}}
	}
	view.code.Menu(pointOnLine(t, view, 2))
	assert.True(t, view.MenuOpen())
	assert.Equal(t, 2, asked.Line)
	assert.Empty(t, asked.Selection, "the line pressed isn't selected")
}

func TestMenuOnTheChangeInFocus(t *testing.T) {
	view := wideView(t, "..+..")
	var asked Target
	view.OnContextMenu = func(target Target) []MenuItem {
		asked = target
		return []MenuItem{{Label: "Explain"}}
	}
	view.openMenuOnChange()
	assert.True(t, view.MenuOpen())
	assert.Equal(t, 2, asked.Line)
	row, _ := view.code.Where(diff.New, 2)
	assert.Equal(t, row.Max.Y, view.menu.at.Y, "under its line")

	view.CloseMenu()
	view.code.SetChange(-1)
	view.openMenuOnChange()
	assert.False(t, view.MenuOpen())
	assert.NotEmpty(t, view.Notices.Notice())
}

func TestOpenMenu(t *testing.T) {
	view := newTestView(t, "+..+")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	var asked Target
	view.OnContextMenu = func(target Target) []MenuItem {
		asked = target
		if target.Change < 0 {
			return nil
		}
		return []MenuItem{{Separator: true}, {Label: "Explain"}}
	}

	view.openMenu(Target{File: view.file, Line: 0, Change: -1}, image.Pt(10, 10), true)
	assert.False(t, view.MenuOpen(), "no entries, no menu")

	view.code.SetChange(0)
	view.openMenu(Target{File: view.file, Line: 3, Change: 1}, image.Pt(10, 10), true)
	require.True(t, view.MenuOpen())
	assert.Equal(t, 1, asked.Change)
	assert.Equal(t, 1, view.Current(), "the change right-clicked comes into focus")
	assert.Equal(t, 1, view.menu.selected, "the first entry that isn't a separator")
}

func TestRunMenuItemClosesFirst(t *testing.T) {
	view := newTestView(t, "+")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	openWhenRun := true
	view.OnContextMenu = func(target Target) []MenuItem {
		return []MenuItem{{Label: "Run", Action: func() { openWhenRun = view.MenuOpen() }}, {Separator: true}}
	}
	view.openMenu(Target{File: view.file, Change: 0}, image.Pt(10, 10), false)

	view.runMenuItem(1)
	assert.True(t, view.MenuOpen(), "a separator runs nothing")
	view.runMenuItem(0)
	assert.False(t, view.MenuOpen())
	assert.False(t, openWhenRun, "the action finds the menu closed")
}

func TestMenuStaysInTheView(t *testing.T) {
	view := newTestView(t, "+")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	view.OnContextMenu = func(target Target) []MenuItem {
		return []MenuItem{{Label: "Explain this change"}, {Label: "Copy as Markdown", Hint: "Ctrl+Shift+C"}}
	}

	view.openMenu(Target{File: view.file, Change: 0}, image.Pt(100, 100), false)
	geometry := view.menuGeometry()
	assert.Equal(t, image.Pt(100, 100), geometry.rect.Min, "opens at the point")
	assert.Len(t, geometry.entries, 2)

	view.openMenu(Target{File: view.file, Change: 0}, image.Pt(795, 595), false)
	geometry = view.menuGeometry()
	assert.True(t, geometry.rect.In(image.Rect(0, 0, 800, 600)), "flipped left and up: %v", geometry.rect)
	assert.Equal(t, 795, geometry.rect.Max.X)
	assert.Equal(t, 595, geometry.rect.Max.Y)
}
