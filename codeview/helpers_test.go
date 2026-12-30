package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/diff"

	"github.com/wolfgarnet/codegrasp/review"
)

// fileFrom builds a review file from a pattern: one character per line,
// '.' unchanged, '+' added, '-' removed.
func fileFrom(pattern string) *review.File {
	file := &diff.File{NewPath: "x.txt", OldPath: "x.txt"}
	before, after := 0, 0
	for _, character := range pattern {
		line := diff.Line{Text: string(character)}
		if character != '+' {
			before++
			line.Old = before
		}
		if character != '-' {
			after++
			line.New = after
		}
		switch character {
		case '+':
			line.Kind = diff.Added
		case '-':
			line.Kind = diff.Removed
		}
		file.Lines = append(file.Lines, line)
	}
	return review.New([]*diff.File{file}).Files[0]
}

// wideView is a test view placed, wide enough to split.
func wideView(t *testing.T, patterns ...string) *CodeView {
	t.Helper()
	view := newTestView(t, patterns...)
	view.SetLocation(image.Rect(0, 0, 3000, 600))
	return view
}

// pointOnLine is a screen point over the start of a diff line's code.
func pointOnLine(t *testing.T, view *CodeView, index int) image.Point {
	t.Helper()
	side, line := view.sideOf(index)
	return pointOnSide(t, view, side, line)
}

// pointOnSide is one over a line of a side, in its pane.
func pointOnSide(t *testing.T, view *CodeView, side diff.Side, line int) image.Point {
	t.Helper()
	rect, ok := view.code.Where(side, line)
	require.True(t, ok, "line %d is on show", line)
	for x := rect.Min.X; x < rect.Max.X; x++ {
		if spot, _ := view.code.SpotAt(image.Pt(x, rect.Min.Y+3)); spot.Named {
			return image.Pt(x, rect.Min.Y+3)
		}
	}
	require.Fail(t, "no code on the line", "%d", line)
	return image.Point{}
}

// spotOf is the first point down the view at which a note with a key is.
func spotOf(t *testing.T, view *CodeView, key string) image.Point {
	t.Helper()
	body := view.layout().body
	for y := body.Min.Y; y < body.Max.Y; y++ {
		if spot, _ := view.code.SpotAt(image.Pt(300, y)); spot.Note == key {
			return image.Pt(300, y+3)
		}
	}
	require.Fail(t, "no such note on show", key)
	return image.Point{}
}

// targetAt is what a menu opened at a point is about.
func targetAt(view *CodeView, point image.Point) Target {
	spot, _ := view.code.SpotAt(point)
	return view.targetOf(spot)
}

// selectLines selects whole lines of a side, as shift and a press do.
func selectLines(view *CodeView, side diff.Side, first int, last int) {
	view.code.PickOn(side, first, last)
}

// selectText selects by letter, as a drag does.
func selectText(view *CodeView, first int, start int, last int, end int) {
	view.code.SelectText(code.Selection{First: first, Start: start, Last: last, End: end})
}
