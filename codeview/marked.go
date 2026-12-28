package codeview

import "github.com/wolfgarnet/codegrasp/review"

// markedLine is the line last clicked in a file: a diff line index, in
// the right pane of a split view or not.
type markedLine struct {
	file  *review.File
	line  int
	right bool
}

// markLine marks the line at a row, when it is a line of code.
func (view *CodeView) markLine(row int, right bool) {
	line := view.lineAt(row, right)
	if line < 0 {
		return
	}
	view.marked = markedLine{file: view.file, line: line, right: right && view.splitRows}
}

// markedRow is the row the marked line is on, -1 when it isn't on show,
// as in a fold.
func (view *CodeView) markedRow() int {
	if !view.HasMarkedLine() {
		return -1
	}
	for row := range view.rows {
		if view.lineAt(row, view.marked.right) == view.marked.line {
			return row
		}
	}
	return -1
}

// shows says the marked line is on a row.
func (marked markedLine) shows(view *CodeView, row int) bool {
	return view.HasMarkedLine() && view.lineAt(row, marked.right) == marked.line
}

// wholeLine is a column past the end of any line, so a selection to it
// takes the whole line.
const wholeLine = 1 << 20

// selectToMarked selects whole lines, from the marked line to the one at
// row, for Shift+click. The mark stays, so another Shift+click selects
// from it again. It reports whether there was a mark to select from.
func (view *CodeView) selectToMarked(row int) bool {
	from := view.markedRow()
	if from < 0 || view.lineAt(row, view.marked.right) < 0 {
		return false
	}
	start, end := Position{Row: from}, Position{Row: row, Column: wholeLine}
	if row < from {
		start, end = Position{Row: from, Column: wholeLine}, Position{Row: row}
	}
	view.selection = Selection{Anchor: start, Head: end, Right: view.marked.right}
	view.selecting = false
	return true
}
