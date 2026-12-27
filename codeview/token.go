package codeview

import (
	"unicode"
	"unicode/utf8"
)

// mouseToken is the token under the mouse: a line, diff line index, the
// pane, and its byte offsets.
type mouseToken struct {
	active bool
	line   int
	right  bool
	start  int
	end    int
}

// shows says the token is on a line, in a pane.
func (token mouseToken) shows(line int, right bool) bool {
	return token.active && token.line == line && token.right == right
}

// tokenAt is the token at a row and display column, in a pane; none past
// the end of the line or on a space.
func (view *CodeView) tokenAt(row int, column int, right bool) mouseToken {
	right = right && view.splitRows
	line := view.lineAt(row, right)
	if line < 0 || column < 0 {
		return mouseToken{}
	}
	text := view.file.Diff.Lines[line].Text
	start, end, ok := tokenBounds(text, OffsetAtColumn(text, column, view.tabWidth))
	if !ok {
		return mouseToken{}
	}
	return mouseToken{active: true, line: line, right: right, start: start, end: end}
}

// tokenBounds are the byte offsets of the token at an offset: a run of
// letters, digits and underscores, a run of operator characters, as
// ":=" or "//", or any other character alone, as a bracket. None on a
// space or past the end.
func tokenBounds(text string, offset int) (int, int, bool) {
	if offset < 0 || offset >= len(text) {
		return 0, 0, false
	}
	at, _ := utf8.DecodeRuneInString(text[offset:])
	if unicode.IsSpace(at) {
		return 0, 0, false
	}
	same := func(rune) bool { return false }
	switch {
	case isWord(at):
		same = isWord
	case isOperator(at):
		same = isOperator
	}
	start := offset
	end := offset + utf8.RuneLen(at)
	if !same(at) {
		return start, end, true
	}
	for start > 0 {
		before, size := utf8.DecodeLastRuneInString(text[:start])
		if !same(before) {
			break
		}
		start -= size
	}
	for end < len(text) {
		next, size := utf8.DecodeRuneInString(text[end:])
		if !same(next) {
			break
		}
		end += size
	}
	return start, end, true
}

// isOperator says a character is part of an operator.
func isOperator(character rune) bool {
	switch character {
	case '+', '-', '*', '/', '%', '&', '|', '^', '<', '>', '=', '!', ':', '~':
		return true
	}
	return false
}

// isWord says a character is part of a name or a number.
func isWord(character rune) bool {
	return character == '_' || unicode.IsLetter(character) || unicode.IsDigit(character)
}
