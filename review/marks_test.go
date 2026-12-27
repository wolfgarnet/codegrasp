package review

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTags(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{name: "none", text: "a plain note", want: nil},
		{name: "one", text: "#auth", want: []string{"auth"}},
		{name: "with words", text: "Checks the token. #auth #hot-path", want: []string{"auth", "hot-path"}},
		{name: "lowercase, once", text: "#Auth #auth", want: []string{"auth"}},
		{name: "punctuation after", text: "see #auth, then #db.", want: []string{"auth", "db"}},
		{name: "a pull request is no tag", text: "fixed in #123", want: nil},
		{name: "a heading is no tag", text: "# Heading", want: nil},
		{name: "inside a word is no tag", text: "a#b", want: nil},
		{name: "folders", text: "#api/v2", want: []string{"api/v2"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, Tags(test.text))
		})
	}
}

func TestMarkOnly(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{text: "#auth", want: true},
		{text: "#auth #db\n#cache", want: true},
		{text: "#auth needs a look", want: false},
		{text: "a note", want: false},
		{text: "", want: false},
	}
	for _, test := range tests {
		t.Run(test.text, func(t *testing.T) {
			assert.Equal(t, test.want, RangeNote{Note: test.text}.MarkOnly())
		})
	}
	kept := WithoutMarks([]RangeNote{{ID: "1", Note: "#auth"}, {ID: "2", Note: "why? #auth"}})
	require.Len(t, kept, 1)
	assert.Equal(t, "2", kept[0].ID)
}

// numbered is a source of count lines, "line 1" and on, with text put at
// the lines given, 1-based.
func numbered(count int, put map[int]string) string {
	var lines []string
	for number := 1; number <= count; number++ {
		line, ok := put[number]
		if !ok {
			line = "line " + strconv.Itoa(number)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func TestPlaceSourceNotes(t *testing.T) {
	note := RangeNote{Path: "a.go", Side: SideNew, First: 2, Last: 3, Text: "func Check() {\n\treturn token", Symbol: "Check"}
	found := func(first int, last int) SymbolFinder {
		return func(name string) (int, int, bool) { return first, last, name == "Check" }
	}
	tests := []struct {
		name     string
		source   string
		find     SymbolFinder
		first    int
		last     int
		bySymbol bool
	}{
		{name: "where it was", source: numbered(10, map[int]string{2: "func Check() {", 3: "\treturn token"}), first: 1, last: 2},
		{name: "moved far", source: numbered(200, map[int]string{150: "func Check() {", 151: "\treturn token"}), first: 149, last: 150},
		{
			name:   "edited: by its symbol",
			source: numbered(10, map[int]string{5: "func Check() {", 6: "\treturn other", 7: "}"}),
			find:   found(5, 7), first: 4, last: 6, bySymbol: true,
		},
		{name: "edited, no finder: lost", source: numbered(10, nil), first: -1, last: -1},
		{name: "symbol gone: lost", source: numbered(10, nil), find: func(string) (int, int, bool) { return 0, 0, false }, first: -1, last: -1},
		{name: "symbol past the end: lost", source: numbered(10, nil), find: found(9, 40), first: -1, last: -1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			file := Source("a.go", test.source)
			file.PlaceRangeNotesBy([]RangeNote{note}, test.find)
			require.Len(t, file.Placed, 1)
			placed := file.Placed[0]
			assert.Equal(t, test.first, placed.First)
			assert.Equal(t, test.last, placed.Last)
			assert.Equal(t, test.bySymbol, placed.BySymbol)
		})
	}
}

func TestShortTextIsNotLookedForAnywhere(t *testing.T) {
	file := Source("a.go", numbered(200, map[int]string{150: "}"}))
	file.PlaceRangeNotes([]RangeNote{{Path: "a.go", Side: SideNew, First: 2, Last: 2, Text: "}"}})
	require.Len(t, file.Placed, 1)
	assert.True(t, file.Placed[0].Lost(), "a brace far away is not the note's")
}
