package codeview

import "github.com/wolfgarnet/codegrasp/diff"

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
	candidates := []int{view.lineAt(view.mouseRow, view.marked.right), -1, view.lineAt(view.markedRow(), view.marked.right)}
	if view.jump.active {
		candidates[1] = view.jump.line
	}
	for _, line := range candidates {
		if line >= 0 && line < len(lines) && lines[line].Kind != diff.Removed {
			return lines[line].New
		}
	}
	return view.TopLine()
}
