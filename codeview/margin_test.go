package codeview

import (
	"image"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"

	"github.com/wolfgarnet/codegrasp/review"
)

func TestMargin(t *testing.T) {
	view := wideView(t, "+")
	source := review.Source("a.go", strings.Repeat("line\n", 10))
	view.ShowSource(source)
	before := pointOnLine(t, view, 6).X

	margin := &Margin{Width: 20}
	for line := range 10 {
		key := map[bool]string{true: "old", false: "new"}[line < 4]
		margin.Lines = append(margin.Lines, MarginLine{Text: key + " commit", Key: key})
	}
	view.SetMargin(source, margin)
	assert.Greater(t, pointOnLine(t, view, 6).X, before, "the code moves right of the margin")
	assert.Same(t, source, view.MarginFile())

	var hovered []string
	var clicked []int
	view.OnMarginHover = func(key string) { hovered = append(hovered, key) }
	view.OnMarginClick = func(_ string, line int) { clicked = append(clicked, line) }
	row, ok := view.code.Where(diff.New, 6)
	require.True(t, ok)
	beside := row.Min.Add(image.Pt(15, 3))
	view.code.Hover(beside, false, false)
	view.code.Press(beside, false)
	assert.Equal(t, []string{"new"}, hovered)
	assert.Equal(t, []int{7}, clicked, "with the line's number")

	view.ShowSource(review.Source("b.go", strings.Repeat("line\n", 10)))
	assert.Equal(t, before, pointOnLine(t, view, 6).X, "another file: no margin")
	view.ShowSource(source)
	assert.Greater(t, pointOnLine(t, view, 6).X, before, "beside its own again")
	view.SetMargin(nil, nil)
	assert.Nil(t, view.MarginFile())
	assert.Equal(t, before, pointOnLine(t, view, 6).X)
}
