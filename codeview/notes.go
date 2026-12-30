package codeview

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/diff"

	"github.com/wolfgarnet/codegrasp/review"
)

// Tone colours an annotation's label.
type Tone = code.Tone

const (
	// ToneComment is a discussion, such as a review thread.
	ToneComment = code.ToneTalk
	// ToneDone is a discussion that is over: resolved, outdated.
	ToneDone    = code.ToneDone
	ToneWarning = code.ToneWarning
	ToneFailure = code.ToneFailure
)

// Annotation is text the app puts under a line: a review thread, a check's
// message. It shows as one row until opened, then its body follows,
// wrapped.
type Annotation struct {
	// Key keeps an annotation open or closed across rebuilds and files.
	Key string
	// Line is the index into Diff.Lines it goes under, or -1 for the top of
	// the file, for one whose line is not in the diff.
	Line int
	// Label shows in the line-number column of its first row.
	Label string
	Tone  Tone
	// Summary is its one row while closed; OpenSummary, when set, heads the
	// body instead while open, so the body needn't repeat the summary.
	Summary     string
	OpenSummary string
	Body        string
	// Open says it starts open.
	Open bool
	// Scope marks the lines from First to Line as what it is about, with a
	// bar beside them, and a box around them while open; Old puts them in
	// the old pane of split rows.
	Scope bool
	First int
	Old   bool
}

// SetAnnotations gives a file its annotations, replacing those it had.
func (view *CodeView) SetAnnotations(file *review.File, annotations []Annotation) {
	if view.annotations == nil {
		view.annotations = map[*review.File][]Annotation{}
	}
	if len(annotations) == 0 {
		delete(view.annotations, file)
	} else {
		view.annotations[file] = annotations
	}
	if file == view.file {
		view.showNotes()
	}
}

// HideNotes hides the notes of a file's changes that an annotation already
// shows, such as a note posted as a thread's comment.
func (view *CodeView) HideNotes(file *review.File, changes map[int]bool) {
	if view.hiddenNotes == nil {
		view.hiddenNotes = map[*review.File]map[int]bool{}
	}
	view.hiddenNotes[file] = changes
	if file == view.file {
		view.showNotes()
	}
}

// ClearAnnotations removes every file's annotations, and shows every note.
func (view *CodeView) ClearAnnotations() {
	view.annotations = nil
	view.hiddenNotes = nil
	view.rangeStates = nil
	if view.file != nil {
		view.showNotes()
	}
}

// ToggleAllAnnotations opens every thread and message in the file, or closes
// them all when every one is open.
func (view *CodeView) ToggleAllAnnotations() {
	left := view.code.State().Notes
	some, allOpen := false, true
	for _, annotation := range view.annotations[view.file] {
		if annotation.Body == "" {
			continue // nothing to open
		}
		open, set := left[annotation.Key]
		some, allOpen = true, allOpen && (open || !set && annotation.Open)
	}
	if !some {
		view.Notices.Notify("No threads or check messages in this file")
		return
	}
	view.code.OpenNotes(!allOpen)
}

// HighlightAnnotation boxes the scope of the annotation with key, as when
// it is picked elsewhere; "" boxes only open ones.
func (view *CodeView) HighlightAnnotation(key string) { view.code.HighlightNote(key) }

// RangeNoteState is what became of a note on selected lines on GitHub.
type RangeNoteState int

const (
	// RangeNoteShown is a note not posted, or edited since.
	RangeNoteShown RangeNoteState = iota
	// RangeNotePosted was posted; it shows, labelled so.
	RangeNotePosted
	// RangeNoteHidden was posted, and a thread on its lines shows it.
	RangeNoteHidden
)

// SetRangeNoteStates says which notes on selected lines were posted, by
// note id. ClearAnnotations forgets them.
func (view *CodeView) SetRangeNoteStates(states map[string]RangeNoteState) {
	view.rangeStates = states
	if view.file != nil {
		view.showNotes()
	}
}

// The reviewer's own notes among those the code shows, told by their keys.
const (
	changeNote = "change"
	rangeNote  = "range"
	oldNote    = "old"
)

// noteKey is the key of a note of the reviewer's: its kind, and its place
// among the file's of that kind.
func noteKey(kind string, index int) string { return "grasp/" + kind + "/" + strconv.Itoa(index) }

// noteOf is the kind and place of a note of the reviewer's by its key; the
// kind is "" for any other.
func noteOf(key string) (string, int) {
	rest, ours := strings.CutPrefix(key, "grasp/")
	kind, number, _ := strings.Cut(rest, "/")
	index, err := strconv.Atoi(number)
	if !ours || err != nil {
		return "", 0
	}
	return kind, index
}

// showNotes gives the code everything said about the file on show.
func (view *CodeView) showNotes() {
	if view.file != nil {
		view.code.SetNotes(view.notes())
	}
}

// notes are the threads and check messages of the file on show, then the
// reviewer's notes: on changes gone, on selected lines, and on changes.
func (view *CodeView) notes() []code.Note {
	var notes []code.Note
	for _, annotation := range view.annotations[view.file] {
		note := code.Note{
			Key: annotation.Key, Line: -1, Label: annotation.Label, Tone: annotation.Tone, Open: annotation.Open,
			Summary: annotation.Summary, OpenSummary: annotation.OpenSummary, Body: annotation.Body,
		}
		view.place(&note, annotation.First, annotation.Line, annotation.Old, annotation.Scope)
		notes = append(notes, note)
	}
	for index, gone := range view.file.Old {
		text := fmt.Sprintf("(on %s, no longer in this diff) %s", gone.Where, gone.Note)
		notes = append(notes, code.Note{Key: noteKey(oldNote, index), Line: -1, Label: "note", Body: text})
	}
	for index, placed := range view.file.Placed {
		state := view.rangeStates[placed.ID]
		if state == RangeNoteHidden {
			continue
		}
		note := code.Note{Key: noteKey(rangeNote, index), Line: -1, Label: "note", Body: placed.Note}
		if state == RangeNotePosted {
			note.Label = "posted"
		}
		switch {
		case placed.Lost():
			note.Body = fmt.Sprintf("(on lines %d–%d, no longer found) %s", placed.RangeNote.First, placed.RangeNote.Last, placed.Note)
		case placed.BySymbol:
			note.Body = fmt.Sprintf("(its lines changed; on %s) %s", placed.Symbol, placed.Note)
		}
		view.place(&note, placed.First, placed.Last, placed.Side == review.SideOld, true)
		notes = append(notes, note)
	}
	for change, written := range view.file.Notes {
		if written == "" || view.hiddenNotes[view.file][change] {
			continue
		}
		note := code.Note{Key: noteKey(changeNote, change), Line: -1, Label: "note", Body: written}
		view.place(&note, 0, view.file.Changes[change].Last, false, false)
		notes = append(notes, note)
	}
	return notes
}

// place puts a note on a line of the diff, or about the lines from first to
// it, on the old side when asked, or when it is only there. With no such line
// it stays at the top.
func (view *CodeView) place(note *code.Note, first int, last int, old bool, scope bool) {
	if last < 0 || last >= len(view.file.Diff.Lines) {
		return
	}
	side, line := view.sideOf(last)
	if old && view.lineOf(last, diff.Old) >= 0 {
		side, line = diff.Old, view.lineOf(last, diff.Old)
	}
	note.Line, note.Old = line, side == diff.Old
	if !scope {
		return
	}
	note.Scope, note.First = true, line
	for index := max(first, 0); index < last; index++ {
		if at := view.lineOf(index, side); at >= 0 {
			note.First = at
			break
		}
	}
}

// pressNote edits a note of the reviewer's that was pressed. A thread or a
// message is opened or closed by the code.
func (view *CodeView) pressNote(note code.Note) {
	switch kind, index := noteOf(note.Key); kind {
	case changeNote:
		view.code.SetChange(index)
		if view.OnEditNote != nil {
			view.OnEditNote(view.file, index)
		}
	case rangeNote:
		if view.OnEditRangeNote != nil {
			view.OnEditRangeNote(view.file, index)
		}
	case oldNote:
		if view.OnEditOldNote != nil {
			view.OnEditOldNote(view.file, index)
		}
	}
}
