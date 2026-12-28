package main

import (
	"fmt"
	"image"
	"strings"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/markdown"

	"github.com/wolfgarnet/codegrasp/navigate"
	"github.com/wolfgarnet/codegrasp/syntax"
)

// referenceItem is a place to list in the references panel: a
// reference, a call, an implementation or a note.
type referenceItem struct {
	navigate.Reference
	// function is the caller or callee, "" for others.
	function string
	// prose says Text is a note, not code: shown as written, uncoloured.
	prose bool
}

// referenceRow is a line of the references panel: a file's heading, or
// one of its places.
type referenceRow struct {
	referenceItem
	heading bool
	count   int
	// name is what was asked about, picked out in the code.
	name string
}

// referenceRows are the items under a heading per file, in the order
// given; a file's places together, numbers aligned.
func referenceRows(items []referenceItem, name string) []*referenceRow {
	var rows []*referenceRow
	var heading *referenceRow
	for _, item := range items {
		if heading == nil || heading.Path != item.Path {
			heading = &referenceRow{referenceItem: item, heading: true, name: name}
			rows = append(rows, heading)
		}
		heading.count++
		rows = append(rows, &referenceRow{referenceItem: item, name: name})
	}
	return rows
}

// referenceLabel is a line of the references panel: a file's path and
// how many places; or a place's line number, its caller or callee, and
// its code coloured as in the view, the name asked about picked out.
func (app *app) referenceLabel(row *referenceRow) string {
	style := app.markdownStyle()
	if row.heading {
		return markdown.Text(row.Path, style.Strong) + markdown.Text(fmt.Sprintf("  %d", row.count), style.Dim)
	}
	label := "  " + markdown.Text(fmt.Sprintf("%5d", row.Line), hexColour(app.theme.LineNumber)) + "  "
	if row.function != "" {
		label += markdown.Text(row.function, style.Emphasis) + markdown.Text("  ·  ", style.Dim)
	}
	text := strings.TrimSpace(strings.ReplaceAll(row.Text, "\t", " "))
	if row.prose {
		return label + markdown.Text(text, "")
	}
	return label + app.colourCode(row.Path, text, row.name)
}

// colourCode is a line of code in BBCode, coloured by its language, and
// name, as a whole word, in the accent colour.
func (app *app) colourCode(path string, code string, name string) string {
	spans := syntax.Highlight(code, syntax.Guess(path, code))
	var line []syntax.Span
	if len(spans) > 0 {
		line = spans[0]
	}
	colours := make([]string, len(code))
	plain := hexColour(app.theme.Code(syntax.Plain, syntax.Plain))
	for index := range colours {
		colours[index] = plain
	}
	for _, span := range line {
		colour := hexColour(app.theme.Code(span.Kind, span.Base))
		for index := max(span.Start, 0); index < span.End && index < len(code); index++ {
			colours[index] = colour
		}
	}
	accent := hexColour(app.theme.Accent)
	for _, start := range wordsAt(code, name) {
		for index := start; index < start+len(name); index++ {
			colours[index] = accent
		}
	}
	var builder strings.Builder
	start := 0
	for index := 1; index <= len(code); index++ {
		if index == len(code) || colours[index] != colours[start] {
			builder.WriteString(markdown.Text(code[start:index], colours[start]))
			start = index
		}
	}
	return builder.String()
}

// wordsAt are the byte offsets where name stands in code as a whole
// word.
func wordsAt(code string, name string) []int {
	if name == "" {
		return nil
	}
	isWord := func(character byte) bool {
		return character == '_' || character >= '0' && character <= '9' || character >= 'a' && character <= 'z' ||
			character >= 'A' && character <= 'Z' || character >= 0x80
	}
	var found []int
	for offset := 0; ; {
		at := strings.Index(code[offset:], name)
		if at < 0 {
			return found
		}
		start, end := offset+at, offset+at+len(name)
		if (start == 0 || !isWord(code[start-1])) && (end == len(code) || !isWord(code[end])) {
			found = append(found, start)
		}
		offset = end
	}
}

// pickReference goes to a place, or to a file's first.
func (app *app) pickReference(row *referenceRow) {
	app.jump(row.Location)
}

// referenceCursor is the hand over a place in the references panel, which
// a click goes to.
func (app *app) referenceCursor(point image.Point) pixframe.Cursor {
	navigator := app.navigator
	if navigator == nil || !navigator.panelOpen || navigator.list == nil {
		return pixframe.CursorDefault
	}
	if _, ok := navigator.list.EntryAt(point.X, point.Y); ok {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}
