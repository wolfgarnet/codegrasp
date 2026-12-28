package main

import (
	"bytes"
	"fmt"
	"image"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/wolfgarnet/pixframe"

	"github.com/wolfgarnet/codegrasp/navigate"
)

func TestReferenceRows(t *testing.T) {
	place := func(path string, line int, text string) referenceItem {
		return referenceItem{Reference: navigate.Reference{Location: navigate.Location{Path: path, Line: line}, Text: text}}
	}
	rows := referenceRows([]referenceItem{place("a.go", 3, "x"), place("a.go", 40, "y"), place("b.go", 1, "z")}, "x")
	var shown []string
	for _, row := range rows {
		if row.heading {
			shown = append(shown, fmt.Sprintf("# %s %d", row.Path, row.count))
		} else {
			shown = append(shown, fmt.Sprintf("%s:%d", row.Path, row.Line))
		}
	}
	assert.Equal(t, []string{"# a.go 2", "a.go:3", "a.go:40", "# b.go 1", "b.go:1"}, shown, "a heading per file, with its count")
	assert.Equal(t, 3, rows[0].Line, "a heading goes to the file's first place")
}

func TestWordsAt(t *testing.T) {
	tests := []struct {
		code string
		name string
		want []int
	}{
		{code: "helper(helper2) + helper", name: "helper", want: []int{0, 18}},
		{code: "x.Area()", name: "Area", want: []int{2}},
		{code: "anything", name: "", want: nil},
	}
	for _, test := range tests {
		t.Run(test.code, func(t *testing.T) {
			assert.Equal(t, test.want, wordsAt(test.code, test.name))
		})
	}
}

func TestReferenceLabelColours(t *testing.T) {
	application := askApp(t, echoAgent)
	row := &referenceRow{referenceItem: referenceItem{
		Reference: navigate.Reference{Location: navigate.Location{Path: "main.go", Line: 4}, Text: "\tprintln(helper())"},
		function:  "main",
	}, name: "helper"}
	label := application.referenceLabel(row)
	assert.Equal(t, "      4  main  ·  println(helper())", stripColour(label))
	accent := "[color=" + hexColour(application.theme.Accent) + "]helper[/color]"
	assert.Contains(t, label, accent, "the name asked about stands out")
	assert.Contains(t, label, "[color="+application.markdownStyle().Emphasis+"]main[/color]", "the caller in its own colour")

	row.prose, row.Text = true, "a note on helper"
	label = application.referenceLabel(row)
	assert.Equal(t, "      4  main  ·  a note on helper", stripColour(label))
	assert.NotContains(t, label, accent, "a note shows as written")
}

func TestPanelsGoUnderBothPanes(t *testing.T) {
	application := moduleApp(t)
	application.newNavigatorPanel(application.face)
	application.showReferences("helper", []navigate.Reference{{Location: navigate.Location{Path: "main.go", Line: 4}, Text: "helper()"}})
	assert.Contains(t, application.below.Children(), application.navigator.panel)
}

func TestReferenceCursor(t *testing.T) {
	application := moduleApp(t)
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	face := text.Face(&text.GoTextFace{Source: source, Size: 12})
	application.newNavigatorPanel(&face)
	application.below = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
	)))
	assert.Equal(t, pixframe.CursorDefault, application.referenceCursor(image.Pt(10, 10)), "no panel open")

	application.showReferences("helper", []navigate.Reference{{Location: navigate.Location{Path: "main.go", Line: 4}, Text: "helper()"}})
	application.below.SetLocation(image.Rect(0, 0, 800, 300))
	application.below.Render(ebiten.NewImage(800, 300))
	rect := application.navigator.list.GetWidget().Rect
	found := false
	for y := rect.Min.Y; y < rect.Max.Y && !found; y++ {
		found = application.referenceCursor(image.Pt(rect.Min.X+40, y)) == pixframe.CursorPointer
	}
	assert.True(t, found, "the hand over a place")
	assert.Equal(t, pixframe.CursorDefault, application.referenceCursor(image.Pt(rect.Min.X+40, rect.Max.Y-2)), "not past the places")
}
