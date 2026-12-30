package codeview

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/diff"

	"github.com/wolfgarnet/codegrasp/review"
)

func TestRangeNotes(t *testing.T) {
	placed := func(id string, side string, first int, last int, note string) review.PlacedNote {
		return review.PlacedNote{RangeNote: review.RangeNote{ID: id, Side: side, First: first + 1, Last: last + 1, Note: note}, First: first, Last: last}
	}
	testCases := []struct {
		name    string
		pattern string
		note    review.PlacedNote
		states  map[string]RangeNoteState
		want    []code.Note
	}{
		{"under its lines", "...+", placed("a", review.SideNew, 0, 1, "why"), nil,
			[]code.Note{{Line: 1, Scope: true, First: 0, Label: "note", Body: "why"}}},
		{"on the old side", ".-+.", placed("a", review.SideOld, 1, 3, "why"), nil,
			[]code.Note{{Line: 2, Old: true, Scope: true, First: 1, Label: "note", Body: "why"}}},
		{"from a line that isn't on its side", ".-+.", placed("a", review.SideNew, 1, 3, "why"), nil,
			[]code.Note{{Line: 2, Scope: true, First: 1, Label: "note", Body: "why"}}},
		{"posted is labelled", "..+", placed("a", review.SideNew, 1, 1, "sent"), map[string]RangeNoteState{"a": RangeNotePosted},
			[]code.Note{{Line: 1, Scope: true, First: 1, Label: "posted", Body: "sent"}}},
		{"hidden once its thread shows it", "..+", placed("a", review.SideNew, 1, 1, "gone"), map[string]RangeNoteState{"a": RangeNoteHidden}, nil},
		{"lost: on top", ".+", review.PlacedNote{RangeNote: review.RangeNote{First: 40, Last: 52, Note: "why"}, First: -1, Last: -1}, nil,
			[]code.Note{{Line: -1, Label: "note", Body: "(on lines 40–52, no longer found) why"}}},
		{"on its declaration: says so", ".+", review.PlacedNote{RangeNote: review.RangeNote{First: 40, Last: 52, Note: "#auth", Symbol: "Check"}, First: 0, Last: 1, BySymbol: true}, nil,
			[]code.Note{{Line: 1, Scope: true, First: 0, Label: "note", Body: "(its lines changed; on Check) #auth"}}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			view := wideView(t, testCase.pattern)
			view.file.Placed = []review.PlacedNote{testCase.note}
			view.SetRangeNoteStates(testCase.states)
			for index := range testCase.want {
				testCase.want[index].Key = noteKey(rangeNote, index)
			}
			assert.ElementsMatch(t, testCase.want, view.code.Notes())
		})
	}
}

func TestNotesOfEveryKind(t *testing.T) {
	view := wideView(t, "..+.-")
	view.file.Notes[0], view.file.Notes[1] = "on a change", "on another"
	view.file.Old = []review.OldNote{{ID: "a", Note: "why", NoteRecord: review.NoteRecord{Where: "a.go:7"}}}
	view.file.Placed = []review.PlacedNote{{RangeNote: review.RangeNote{Side: review.SideNew, Note: "on lines"}, First: 0, Last: 0}}
	view.SetAnnotations(view.file, []Annotation{{Key: "thread:a", Line: 1, Summary: "ana: why?", Body: "why?", Label: "talk", Tone: ToneComment}})
	view.HideNotes(view.file, map[int]bool{1: true})

	bodies := map[string]string{}
	for _, note := range view.code.Notes() {
		bodies[note.Key] = note.Body
	}
	assert.Equal(t, map[string]string{
		"thread:a": "why?", noteKey(oldNote, 0): "(on a.go:7, no longer in this diff) why", noteKey(rangeNote, 0): "on lines", noteKey(changeNote, 0): "on a change",
	}, bodies, "the hidden one left out")

	changed, ranged, old := -1, -1, -1
	view.OnEditNote = func(_ *review.File, change int) { changed = change }
	view.OnEditRangeNote = func(_ *review.File, index int) { ranged = index }
	view.OnEditOldNote = func(_ *review.File, index int) { old = index }
	view.code.SetChange(1)
	for _, key := range []string{noteKey(changeNote, 0), noteKey(rangeNote, 0), noteKey(oldNote, 0)} {
		view.code.Press(spotOf(t, view, key), false)
	}
	assert.Equal(t, []int{0, 0, 0}, []int{changed, ranged, old}, "a press edits it")
	assert.Equal(t, 0, view.Current(), "its change in focus")

	assert.True(t, targetAt(view, spotOf(t, view, noteKey(rangeNote, 0))).HasRangeNote)
	assert.True(t, targetAt(view, spotOf(t, view, noteKey(oldNote, 0))).HasOldNote)
	assert.Equal(t, 0, targetAt(view, spotOf(t, view, noteKey(changeNote, 0))).Change)
	thread := targetAt(view, spotOf(t, view, "thread:a"))
	assert.Equal(t, "thread:a", thread.Annotation)
	assert.Equal(t, []int{-1, -1}, []int{thread.Line, thread.Change})
	_, change, ok := view.ChangeAt(spotOf(t, view, noteKey(changeNote, 0)))
	assert.True(t, ok)
	assert.Equal(t, 0, change)

	view.ClearAnnotations()
	assert.Len(t, view.code.Notes(), 4, "the thread gone, the hidden note back")
}

func TestOldNotesOnAFileThatIsNotText(t *testing.T) {
	view := wideView(t, "+")
	picture := review.New([]*diff.File{{OldPath: "a.png", NewPath: "a.png", Binary: true}})
	picture.Files[0].Old = []review.OldNote{{ID: "a", Note: "why", NoteRecord: review.NoteRecord{Where: "a.png"}}}
	view.SetReview(picture)
	assert.NotEqual(t, spotOf(t, view, noteKey(oldNote, 0)).Y, 0)
}

func TestToggleAllAnnotations(t *testing.T) {
	view := wideView(t, "..+")
	open := func() map[string]bool { return view.code.State().Notes }
	view.ToggleAllAnnotations()
	assert.NotEmpty(t, view.Notices.Notice(), "there are none")
	view.SetAnnotations(view.file, []Annotation{
		{Key: "a", Line: 0, Summary: "s", Body: "b", Open: true}, {Key: "b", Line: 1, Summary: "s", Body: "b"}, {Key: "c", Line: 1, Summary: "alone"},
	})
	view.ToggleAllAnnotations()
	assert.Equal(t, map[string]bool{"a": true, "b": true}, open(), "one was closed: all open")
	view.ToggleAllAnnotations()
	assert.Equal(t, map[string]bool{"a": false, "b": false}, open())
	view.Refresh()
	assert.Equal(t, map[string]bool{"a": false, "b": false}, open(), "kept")
}

func TestPressingBesideAChangeChecksIt(t *testing.T) {
	view := wideView(t, ".+.+")
	row, ok := view.code.Where(diff.New, 3)
	require.True(t, ok)
	point := row.Min
	point.X, point.Y = point.X+12, point.Y+3
	spot, _ := view.code.SpotAt(point)
	require.True(t, view.takePress(spot, point))
	assert.Equal(t, []bool{false, true}, view.file.Checked)
	assert.Equal(t, 1, view.Current())
	assert.True(t, view.fades(code.Drawn{Change: 1}), "checked: its code fades")
	assert.False(t, view.fades(code.Drawn{Change: 0}))
	assert.False(t, view.fades(code.Drawn{Change: -1}))
	view.takePress(spot, point)
	assert.Equal(t, []bool{false, false}, view.file.Checked)

	spot, _ = view.code.SpotAt(pointOnLine(t, view, 3))
	assert.False(t, view.takePress(spot, point), "on its code: the code's")
	row, _ = view.code.Where(diff.New, 0)
	spot, _ = view.code.SpotAt(row.Min)
	assert.False(t, view.takePress(spot, row.Min), "beside no change")
}

func TestDrawing(t *testing.T) {
	view := wideView(t, "..+.-+...................", "+")
	view.file.Checked[0], view.file.Fresh[1] = true, true
	view.file.Notes[1] = "why"
	view.OnGroupMark = func(_ *review.File, change int) GroupMark {
		return GroupMark{Colour: view.theme.Accent, Moved: true, Outside: change == 1}
	}
	view.SetAnnotations(view.file, []Annotation{{Key: "a", Line: 5, First: 4, Scope: true, Summary: "s", Body: "b", Open: true}})
	view.OnContextMenu = func(Target) []MenuItem { return []MenuItem{{Label: "Explain", Hint: "x"}} }
	view.openMenuOnChange()
	view.SetSearch(".")
	screen := ebiten.NewImage(3000, 600)
	for _, split := range []bool{false, true} {
		view.SetSplit(split)
		assert.NotPanics(t, func() { view.Render(screen) })
	}
	assert.Equal(t, view.theme.TickChecked, view.tick(0))
	assert.Equal(t, view.theme.Fresh, view.tick(1))
	view.SetReview(review.New(nil))
	assert.NotPanics(t, func() { view.Render(screen) })
	assert.Equal(t, -1, view.Current())
}
