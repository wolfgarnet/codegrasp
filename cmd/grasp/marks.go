package main

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/syntax/units"

	"github.com/wolfgarnet/codegrasp/review"
)

// untagged heads the notes with no tag in the marks list.
const untagged = "Notes"

// marksPane is the marks and notes in the left pane, in place of the
// tree: grouped by tag, then the notes with none.
type marksPane struct {
	list *widget.List
}

// markRow is a line of the marks list: a tag's heading, or a note under
// it.
type markRow struct {
	// tag is the heading's tag, untagged for the notes with none.
	tag     string
	heading bool
	count   int
	note    review.RangeNote
	// line is where the note is now, 1-based; lost says it isn't found.
	line int
	lost bool
}

// noteStore keeps the notes on lines: the repository's store, else, as in
// tests, the review's.
func (app *app) noteStore() review.RangeNotes {
	if app.notes != nil {
		return app.notes
	}
	reviewed := app.view.Review()
	if app.browsing() && app.browser.review != nil {
		reviewed = app.browser.review
	}
	return reviewed.RangeNoteStore()
}

// allRangeNotes is every note on lines kept, in any file.
func (app *app) allRangeNotes() []review.RangeNote {
	notes := app.noteStore()
	if notes == nil {
		return nil
	}
	return notes.RangeNotes()
}

// symbolFinder finds Go declarations in a file's new side, so a note
// whose lines were edited stays on its declaration; nil for other files.
func symbolFinder(file *review.File) review.SymbolFinder {
	if path.Ext(file.Diff.NewPath) != ".go" {
		return nil
	}
	source, read := "", false
	return func(name string) (int, int, bool) {
		if !read {
			newSide := file.Diff.Text(diff.New)
			source, read = newSide.Source, true
		}
		unit, ok := units.FindGoSymbol(source, name)
		return unit.First + 1, unit.Last + 1, ok
	}
}

// placeNotesOn places the notes kept on a file outside the review.
func (app *app) placeNotesOn(file *review.File) {
	file.PlaceRangeNotesBy(app.allRangeNotes(), symbolFinder(file))
}

// anchorNote records what finds a new note's lines again: the Go
// declaration they are in, and the commit browsed.
func (app *app) anchorNote(file *review.File, note *review.RangeNote) {
	if note.Side == review.SideNew && path.Ext(note.Path) == ".go" {
		newSide := file.Diff.Text(diff.New)
		if name, ok := units.GoSymbol(newSide.Source, note.First-1); ok {
			note.Symbol = name
		}
	}
	if app.browsing() {
		note.Revision = app.browser.revision
	}
}

// markUnit opens the editor on the lines of a code unit, diff line
// indexes first to last, for a mark: its #tags.
func (app *app) markUnit(file *review.File, first int, last int, name string) {
	note, ok := review.RangeNoteOn(file.Diff, first, last, false)
	if !ok {
		return
	}
	app.anchorNote(file, &note)
	app.openRangeNote(file, note)
	app.editor.label.Label = "Mark " + name + " — #tags, and a note if you like"
}

// toggleMarks is M while browsing: the marks and notes in the left pane,
// or the tree back.
func (app *app) toggleMarks() {
	browser := app.browser
	if browser.marks != nil {
		app.closeMarks()
		return
	}
	browser.history, browser.outline, browser.requests = nil, nil, nil
	browser.marks = &marksPane{}
	browser.marks.list = app.leftKit().List(0,
		func(entry any) string { return app.markLabel(entry.(*markRow)) },
		func(entry any) { app.pickMark(entry.(*markRow)) },
		widget.ListOpts.AllowReselect(),
		widget.ListOpts.EntryProcessBBCode(true), // the tags take their own colour
	)
	app.listMarks()
	app.placeBrowsePane()
}

// marksOpen says the marks are on show, for Escape.
func (app *app) marksOpen() bool {
	return app.browsing() && app.browser.marks != nil
}

// closeMarks puts the tree back.
func (app *app) closeMarks() {
	app.browser.marks = nil
	app.placeBrowsePane()
}

// listMarks lists the notes kept, each under its tags, where they are
// now in the files browsed.
func (app *app) listMarks() {
	app.followMovedNotes()
	rows := app.markRows(app.allRangeNotes())
	entries := make([]any, len(rows))
	for index, row := range rows {
		entries[index] = row
	}
	app.browser.marks.list.SetEntries(entries)
}

// markRows are the notes under their tags, tags by name, then the notes
// with none; in each, by path and line.
func (app *app) markRows(notes []review.RangeNote) []*markRow {
	byTag := map[string][]*markRow{}
	for _, note := range notes {
		line, lost := app.noteLine(note)
		tags := note.Tags()
		if len(tags) == 0 {
			tags = []string{untagged}
		}
		for _, tag := range tags {
			byTag[tag] = append(byTag[tag], &markRow{tag: tag, note: note, line: line, lost: lost})
		}
	}
	var tags []string
	for tag := range byTag {
		if tag != untagged {
			tags = append(tags, tag)
		}
	}
	slices.Sort(tags)
	if _, ok := byTag[untagged]; ok {
		tags = append(tags, untagged)
	}
	var rows []*markRow
	for _, tag := range tags {
		under := byTag[tag]
		slices.SortStableFunc(under, func(first *markRow, second *markRow) int {
			if compared := strings.Compare(first.note.Path, second.note.Path); compared != 0 {
				return compared
			}
			return first.line - second.line
		})
		rows = append(rows, &markRow{tag: tag, heading: true, count: len(under)})
		rows = append(rows, under...)
	}
	return rows
}

// noteLine is where a note is now in the file browsed, 1-based, or where
// it was and lost when it isn't found.
func (app *app) noteLine(note review.RangeNote) (int, bool) {
	if note.Side != review.SideNew {
		return note.First, false // the old side of a review: not browsed
	}
	file, err := app.browseSource(note.Path)
	if err != nil {
		return note.First, true
	}
	for _, placed := range file.Placed {
		if placed.ID != note.ID {
			continue
		}
		if placed.Lost() {
			return note.First, true
		}
		return file.Diff.Lines[placed.First].New, false
	}
	return note.First, true
}

// followMovedNotes moves the notes whose lines are lost to the file their
// declaration moved to, found by Go navigation's index, and keeps them
// there. A name found in more than one file goes to the one in the
// note's own folder, else stays lost.
func (app *app) followMovedNotes() {
	if app.navigator == nil || app.navigator.index == nil {
		return
	}
	symbols := app.navigator.index.Symbols()
	moved := false
	for _, note := range app.allRangeNotes() {
		if note.Symbol == "" || note.Side != review.SideNew {
			continue
		}
		if _, lost := app.noteLine(note); !lost {
			continue
		}
		var paths []string
		for _, symbol := range symbols {
			if symbol.Name == note.Symbol && symbol.Path != note.Path && !slices.Contains(paths, symbol.Path) {
				paths = append(paths, symbol.Path)
			}
		}
		target := ""
		for _, candidate := range paths {
			if len(paths) == 1 || path.Dir(candidate) == path.Dir(note.Path) {
				target = candidate
				break
			}
		}
		if target == "" {
			continue
		}
		file, err := app.browseSource(target)
		if err != nil {
			continue
		}
		unit, ok := symbolFinder(file), false
		first, last := 0, 0
		if unit != nil {
			first, last, ok = unit(note.Symbol)
		}
		if !ok {
			continue
		}
		note.Path, note.First, note.Last = target, first, last
		if err := review.SaveRangeNote(app.noteStore(), note); err != nil {
			app.notices.SetProblem("Not saved: " + err.Error())
			return
		}
		moved = true
	}
	if moved {
		app.placeSourceNotes()
	}
}

// markLabel is a line of the marks list: a tag and how many, or a note's
// place and its first words.
func (app *app) markLabel(row *markRow) string {
	if row.heading {
		name := "#" + row.tag
		if row.tag == untagged {
			name = untagged
		}
		return app.listMark(markdown.Text(name, "")) + fmt.Sprintf(" (%d)", row.count)
	}
	where := fmt.Sprintf("%s:%d", row.note.Path, row.line)
	text := noteGist(row.note)
	if row.lost {
		text = "(lost) " + text
	}
	// Paths and notes are anyone's text: what reads as a colour tag stays
	// text.
	return "  " + markdown.Text(where, "") + "  " + markdown.Text(text, "")
}

// noteGist is a note's first line without its tags; for a mark alone, its
// declaration or its first line of code.
func noteGist(note review.RangeNote) string {
	var words []string
	for _, word := range strings.Fields(firstLine(note.Note)) {
		if len(review.Tags(word)) == 0 {
			words = append(words, word)
		}
	}
	if len(words) > 0 {
		return strings.Join(words, " ")
	}
	if note.Symbol != "" {
		return note.Symbol
	}
	return strings.TrimSpace(firstLine(note.Text))
}

// pickMark goes to a note, or shows the tree with only the files a tag's
// notes are in.
func (app *app) pickMark(row *markRow) {
	if row.heading {
		app.filterTree(row.tag)
		return
	}
	line := row.line
	if row.lost {
		line = 0
	}
	app.browseFile(row.note.Path, line, true)
}

// filterTree shows only the files holding a note with tag, every folder
// open, in place of the marks.
func (app *app) filterTree(tag string) {
	browser := app.browser
	var paths []string
	for _, note := range app.allRangeNotes() {
		tags := note.Tags()
		if len(tags) == 0 {
			tags = []string{untagged}
		}
		if slices.Contains(tags, tag) && !slices.Contains(paths, note.Path) {
			paths = append(paths, note.Path)
		}
	}
	if browser.filter == "" {
		browser.all, browser.unfiltered = browser.tree.List(), browser.tree.State()
	}
	list := browser.listed(paths)
	list.Open = true
	browser.tree.SetFiles(list)
	browser.tree.Show(browser.shown)
	browser.filter = tag
	browser.marks = nil
	app.placeBrowsePane()
}

// filtered says the tree shows a tag's files only, for Escape.
func (app *app) filtered() bool {
	return app.browsing() && app.browser.filter != ""
}

// clearFilter shows every file again.
func (app *app) clearFilter() {
	browser := app.browser
	browser.tree.SetFiles(browser.all)
	browser.tree.SetState(browser.unfiltered)
	browser.tree.Show(browser.shown)
	browser.filter = ""
	app.placeBrowsePane()
}
