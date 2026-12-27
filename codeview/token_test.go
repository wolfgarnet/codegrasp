package codeview

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTokenBounds(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		offset int
		token  string
	}{
		{"a name", "\tsum += each.Area()", 2, "sum"},
		{"its start", "\tsum += each.Area()", 1, "sum"},
		{"a method", "\tsum += each.Area()", 13, "Area"},
		{"an operator", "\tsum += each.Area()", 6, "+="},
		{"a dot", "\tsum += each.Area()", 12, "."},
		{"a bracket alone", "f(())", 2, "("},
		{"a comment's slashes", "x // why", 3, "//"},
		{"a number", "limit = 10_000", 10, "10_000"},
		{"beyond ASCII", "größe := 1", 2, "größe"},
		{"a space", "a b", 1, ""},
		{"a tab", "\tx", 0, ""},
		{"past the end", "ab", 2, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start, end, ok := tokenBounds(test.text, test.offset)
			if test.token == "" {
				assert.False(t, ok)
				return
			}
			assert.True(t, ok)
			assert.Equal(t, test.token, test.text[start:end])
		})
	}
}

func TestTokenUnderTheMouse(t *testing.T) {
	view := newTestView(t, "...")
	view.file.Diff.Lines[1].Text = "\tvalue := compute(1)"
	row := view.rowOfLine(1)
	token := view.tokenAt(row, view.tabWidth+2, false)
	assert.True(t, token.shows(1, false))
	assert.False(t, token.shows(0, false))
	assert.Equal(t, "value", view.file.Diff.Lines[1].Text[token.start:token.end], "columns count a tab as its width")
	assert.False(t, view.tokenAt(row, 200, false).active, "past the end")
	assert.False(t, view.tokenAt(-1, 2, false).active, "no row")
}
