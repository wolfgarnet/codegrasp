package main

import (
	"fmt"
	"strings"

	"github.com/wolfgarnet/codegrasp/ask"
	"github.com/wolfgarnet/codegrasp/codeview"
	"github.com/wolfgarnet/codegrasp/export"
	"github.com/wolfgarnet/codegrasp/navigate"
	"github.com/wolfgarnet/codegrasp/review"
)

// noteSelection opens the note editor on the lines the selection touches.
func (app *app) noteSelection() {
	file := app.view.File()
	first, last, old, ok := app.view.SelectedLines()
	if file == nil || !ok {
		return
	}
	note, ok := review.RangeNoteOn(file.Diff, first, last, old)
	if !ok {
		app.notices.Notify("Nothing to note: the selection has no lines on that side")
		return
	}
	if app.pull != nil && !app.browsing() {
		note.Pull = app.pull.opened.Pull.Number
	}
	app.anchorNote(file, &note)
	app.openRangeNote(file, note)
}

// editRangeNote opens the editor on a note on selected lines of a file.
func (app *app) editRangeNote(file *review.File, index int) {
	if index < 0 || index >= len(file.Placed) {
		return
	}
	app.openRangeNote(file, file.Placed[index].RangeNote)
}

func (app *app) openRangeNote(file *review.File, note review.RangeNote) {
	if !app.editor.isOpen() && !app.editor.removePending {
		app.right.AddChild(app.editor.row)
	}
	app.editor.removePending = false
	app.editor.file, app.editor.change, app.editor.rangeNote, app.editor.oldNote = file, -1, &note, nil
	app.editor.request = nil
	app.editor.use(app.editor.noteInput)
	app.editor.label.Label = "Note on " + export.RangeLocation(note)
	app.editor.input.SetText(note.Note)
	app.editor.focusPending = true
	app.view.Suspended = true
}

// saveRangeNote keeps a note on selected lines, "" deleting it, and shows
// it on every file it is on.
func (app *app) saveRangeNote(note review.RangeNote, text string) {
	note.Note = strings.TrimSpace(text)
	if notes := app.noteStore(); notes != nil {
		if err := review.SaveRangeNote(notes, note); err != nil {
			app.notices.SetProblem("Not saved: " + err.Error())
		}
	}
	app.view.Review().PlaceRangeNotesAgain()
	if app.browsing() && app.browser.review != nil {
		app.browser.review.PlaceRangeNotesAgain()
	}
	app.placeSourceNotes()
	if app.marksOpen() {
		app.listMarks()
	}
	app.refreshOtherNotes()
	app.view.ClearSelection()
	app.view.Refresh()
}

// editOldNote opens the editor on a note whose change is gone.
func (app *app) editOldNote(file *review.File, index int) {
	if index < 0 || index >= len(file.Old) {
		return
	}
	note := file.Old[index]
	if !app.editor.isOpen() && !app.editor.removePending {
		app.right.AddChild(app.editor.row)
	}
	app.editor.removePending = false
	app.editor.file, app.editor.change, app.editor.rangeNote, app.editor.oldNote = file, -1, nil, &note
	app.editor.request = nil
	app.editor.use(app.editor.noteInput)
	app.editor.label.Label = "Note on " + note.Where + " (no longer in this diff)"
	app.editor.input.SetText(note.Note)
	app.editor.focusPending = true
	app.view.Suspended = true
}

// saveOldNote keeps a note whose change is gone; "" deletes it.
func (app *app) saveOldNote(note review.OldNote, text string) {
	if err := app.view.Review().SetOldNote(note, strings.TrimSpace(text)); err != nil {
		app.notices.SetProblem("Not saved: " + err.Error())
	}
	app.view.Refresh()
}

// oldNoteItems are the context menu of a note whose change is gone.
func (app *app) oldNoteItems(file *review.File, index int) []codeview.MenuItem {
	if index >= len(file.Old) {
		return nil
	}
	note := file.Old[index]
	return []codeview.MenuItem{
		{Label: "Edit note", Action: func() { app.editOldNote(file, index) }},
		{Label: "Delete note", Action: func() { app.saveOldNote(note, "") }},
	}
}

// placeSourceNotes places the notes on selected lines again on the files
// navigation opened and those browsed, which are not in the review.
func (app *app) placeSourceNotes() {
	if app.navigator != nil && app.navigator.rangeNotes != nil {
		for _, file := range app.navigator.sources {
			app.placeNotesOn(file)
		}
	}
	if app.browser != nil {
		for _, file := range app.browser.sources {
			app.placeNotesOn(file)
		}
	}
}

// rangeNoteItems are the context menu of a note on selected lines.
func (app *app) rangeNoteItems(file *review.File, index int) []codeview.MenuItem {
	if index >= len(file.Placed) {
		return nil
	}
	placed := file.Placed[index]
	note := placed.RangeNote
	items := []codeview.MenuItem{
		{Label: "Edit note", Action: func() { app.openRangeNote(file, note) }},
		{Label: "Delete note", Action: func() { app.saveRangeNote(note, "") }},
	}
	if !app.browsing() || !app.view.InSource() || placed.Lost() {
		return items
	}
	// The code a mark or note is on, asked about as code read.
	name := note.Symbol
	if name == "" {
		name = fmt.Sprintf("lines %d–%d", file.Diff.Lines[placed.First].New, file.Diff.Lines[placed.Last].New)
	}
	context := ask.UnitContext(file, placed.First, placed.Last, placed.First, name, "", "")
	context.Notes = rangeNotesBetween(file, placed.First, placed.Last)
	unit := unitAsk{
		askTarget: askTarget{about: name + " in " + file.Diff.Path(), context: context, file: file, change: -1},
		name:      name, first: placed.First, last: placed.Last, onNew: true,
	}
	read := app.readingTarget(file, unit)
	items = append(items, codeview.MenuItem{Separator: true},
		codeview.MenuItem{Label: "Explain the code it is on", Action: func() { app.askReading(read, kindExplain, app.explain.Unit) }},
		codeview.MenuItem{Label: "Ask about the code it is on…", Action: func() { app.startAskAbout(read) }},
		codeview.MenuItem{Label: "Change request on the code it is on…", Action: func() {
			app.openRequestEditor(file, app.newRequest(file, placed.First, placed.Last, read.symbol), "", name)
		}},
	)
	return items
}

// rangeNotesBetween are the notes on selected lines that overlap the diff
// lines first to last of a file, written out for a question.
func rangeNotesBetween(file *review.File, first int, last int) string {
	var notes []string
	for _, placed := range file.Placed {
		if placed.Lost() || placed.Last < first || placed.First > last {
			continue
		}
		notes = append(notes, fmt.Sprintf("On %s:\n%s", export.RangeLocation(placed.RangeNote), placed.Note))
	}
	return capText(strings.Join(notes, "\n\n"), maxThreads)
}

// otherNotes are the notes on selected lines of files outside the review,
// listed last in the file list so they aren't forgotten. It is a pointer
// in the list, which compares its entries.
type otherNotes struct {
	notes []review.RangeNote
}

func (other *otherNotes) label() string {
	if len(other.notes) == 1 {
		return "1 note in another file"
	}
	return fmt.Sprintf("%d notes in other files", len(other.notes))
}

// selectShownFile selects the shown file in the file list again, without
// showing it anew.
func (app *app) selectShownFile() {
	files := app.view.Review().Files
	if index := app.view.FileIndex(); index >= 0 && index < len(files) {
		app.selectListFile(files[index])
	}
}

// showOtherNotes lists the notes on files outside the review in the
// references panel: a click goes to one.
func (app *app) showOtherNotes(other *otherNotes) {
	notes := other.notes
	navigator := app.navigator
	if navigator == nil || navigator.panel == nil {
		app.notices.Notify("Notes in other files: " + strings.Join(otherWheres(notes), ", ") + " (E exports them)")
		return
	}
	items := make([]referenceItem, len(notes))
	for index, note := range notes {
		where := navigate.Location{Path: note.Path, Line: note.First, Column: 1}
		items[index] = referenceItem{Reference: navigate.Reference{Location: where, Text: firstLine(note.Note)}, prose: true}
	}
	app.fillReferences(other.label(), "", items)
}

func otherWheres(notes []review.RangeNote) []string {
	var wheres []string
	for _, note := range notes {
		wheres = append(wheres, export.RangeLocation(note))
	}
	return wheres
}

// refreshOtherNotes lists the notes in other files again, when there are
// or were some, keeping the shown file selected.
func (app *app) refreshOtherNotes() {
	reviewed := app.view.Review()
	listed := false
	if len(app.entries) > 0 {
		_, listed = app.entries[len(app.entries)-1].(*otherNotes)
	}
	if !listed && len(export.Elsewhere(reviewed)) == 0 {
		return
	}
	app.setEntries(reviewed)
	app.selectShownFile()
}
