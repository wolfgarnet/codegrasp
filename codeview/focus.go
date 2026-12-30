package codeview

import "github.com/wolfgarnet/pixframe/diff"

// Graph is a kind of graph asked for by its key.
type Graph int

// The graphs a key asks for.
const (
	GraphCalls Graph = iota
	GraphImports
	GraphTypes
)

// FocusLine is the new line number a key is about: the line under the
// mouse, else the line last gone to, else the marked line, else the top
// line; 0 for none. A click ends the jump's mark, so the newer of the
// two wins.
func (view *CodeView) FocusLine() int {
	if view.file == nil {
		return 0
	}
	lines := view.file.Diff.Lines
	var candidates []int
	add := func(side diff.Side, line int, ok bool) {
		if ok {
			candidates = append(candidates, view.indexOf(side, line))
		}
	}
	add(view.code.LineOn(view.mouse))
	piece, marked := view.code.Marked()
	add(piece.Side, piece.Line, marked)
	side, line, _, picked := view.code.PickedOn()
	add(side, line, picked)
	for _, index := range candidates {
		if index >= 0 && lines[index].On(diff.New) {
			return lines[index].New
		}
	}
	return view.TopLine()
}
