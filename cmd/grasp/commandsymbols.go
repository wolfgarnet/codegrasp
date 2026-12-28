package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/wolfgarnet/pixframe/palette"

	"github.com/wolfgarnet/codegrasp/export"
	"github.com/wolfgarnet/codegrasp/navigate"
	"github.com/wolfgarnet/codegrasp/store"
)

// maxSymbols caps the symbols scored for a query; a large module has
// tens of thousands.
const maxSymbols = 500

// symbolEntries are the Go declarations whose names match query, best
// first, once navigation's index is ready.
func (app *app) symbolEntries(query string, skip map[store.Recent]bool) []*commandEntry {
	if query == "" {
		return nil
	}
	return app.matchSymbols(query, skip, func(navigate.Symbol) bool { return true })
}

// symbolKinds are the kinds a query can name before a colon, and the
// symbols' kinds each takes.
var symbolKinds = map[string][]string{
	"type":   {"type"},
	"func":   {"func", "method"},
	"method": {"method"},
	"const":  {"const"},
	"var":    {"var"},
	"pkg":    nil, // packages, not declarations
}

// symbolKind reads a query naming a kind, "type:Square"; ok is false for
// any other query.
func symbolKind(query string) (string, string, bool) {
	kind, name, found := strings.Cut(query, ":")
	if !found {
		return "", "", false
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if _, known := symbolKinds[kind]; !known {
		return "", "", false
	}
	return kind, strings.TrimSpace(name), true
}

// kindEntries are the declarations of a kind whose names match name,
// every one for no name; or for pkg, the packages.
func (app *app) kindEntries(kind string, name string) []*commandEntry {
	if kind == "pkg" {
		return app.packageEntries(name)
	}
	kinds := symbolKinds[kind]
	return app.matchSymbols(name, nil, func(symbol navigate.Symbol) bool { return slices.Contains(kinds, symbol.Kind) })
}

// packageEntries are the module's packages whose folder or name match
// query: picking one shows its outline while browsing, else its first
// file.
func (app *app) packageEntries(query string) []*commandEntry {
	if app.navigator == nil || app.navigator.index == nil {
		return nil
	}
	firstFile := map[string]string{}
	names := map[string]string{}
	for _, symbol := range outlineSymbols(app.navigator.index.Symbols()) {
		folder := path.Dir(symbol.Path)
		if first, ok := firstFile[folder]; !ok || symbol.Path < first {
			firstFile[folder] = symbol.Path
		}
		names[folder] = symbol.Package
	}
	type scored struct {
		entry *commandEntry
		score int
	}
	var found []scored
	for folder, file := range firstFile {
		score, positions, ok := palette.MatchPath(query, folder)
		if query == "" {
			score, positions, ok = 0, nil, true
		}
		if !ok {
			continue
		}
		found = append(found, scored{&commandEntry{
			section: sectionSymbols, label: folder, positions: positions,
			hint: "package " + names[folder],
			run:  func() { app.showPackage(folder, file) },
		}, score})
	}
	slices.SortFunc(found, func(first scored, second scored) int { return strings.Compare(first.entry.label, second.entry.label) })
	if query != "" {
		sortScored(found, func(index int) int { return found[index].score })
	}
	entries := make([]*commandEntry, len(found))
	for index, one := range found {
		entries[index] = one.entry
	}
	return entries
}

// showPackage shows a package: unfolded in the module's outline while
// browsing the working tree, else its first file.
func (app *app) showPackage(folder string, file string) {
	if app.browsing() && app.browser.revision == "" {
		if app.browser.outline == nil || app.browser.outline.file != "" {
			app.toggleOutline(false)
		}
		if pane := app.browser.outline; pane != nil {
			pane.open[folder] = true
			app.listOutline()
		}
	}
	app.jump(navigate.Location{Path: file, Line: 1})
}

// matchSymbols are the declarations kept whose names match query, best
// first; every one kept, by name, for no query.
func (app *app) matchSymbols(query string, skip map[store.Recent]bool, keep func(navigate.Symbol) bool) []*commandEntry {
	if app.navigator == nil || app.navigator.index == nil {
		return nil
	}
	type scored struct {
		entry *commandEntry
		score int
	}
	var found []scored
	for _, symbol := range app.navigator.index.Symbols() {
		if !keep(symbol) {
			continue
		}
		score, positions, ok := palette.Match(query, symbol.Name)
		if query == "" {
			score, positions, ok = 0, nil, true
		}
		if !ok {
			continue
		}
		location := symbol.Location
		recent := store.Recent{Kind: "line", ID: fmt.Sprintf("%s:%d", location.Path, location.Line)}
		if skip[recent] {
			continue
		}
		found = append(found, scored{&commandEntry{
			section: sectionSymbols, label: symbol.Name, positions: positions,
			hint:   symbol.Kind + " in " + symbol.Package,
			run:    func() { app.jump(location) },
			recent: recent,
		}, score})
	}
	if query != "" {
		sortScored(found, func(index int) int { return found[index].score })
	}
	var entries []*commandEntry
	for index, one := range found {
		if index == maxSymbols {
			break
		}
		entries = append(entries, one.entry)
	}
	return entries
}

// textHit is the first line of text holding query, ignoring case, with the
// rune offsets of the match in it; ok false when none does.
func textHit(text string, query string) (string, []int, bool) {
	wanted := strings.ToLower(query)
	for _, line := range strings.Split(text, "\n") {
		shown := strings.TrimSpace(strings.ReplaceAll(line, "\t", " "))
		at := strings.Index(strings.ToLower(shown), wanted)
		if at < 0 {
			continue
		}
		start := utf8.RuneCountInString(shown[:at])
		positions := make([]int, utf8.RuneCountInString(query))
		for index := range positions {
			positions[index] = start + index
		}
		return shown, positions, true
	}
	return "", nil, false
}

// hitEntry is a note or a thread whose text holds the query: its place,
// then the line that holds it.
func hitEntry(section string, place string, text string, query string, hint string, run func()) (*commandEntry, bool) {
	shown, positions, ok := textHit(text, query)
	if !ok {
		return nil, false
	}
	prefix := utf8.RuneCountInString(place + "  ")
	for index := range positions {
		positions[index] += prefix
	}
	return &commandEntry{
		section: section, label: place + "  " + shown, positions: positions, hint: hint,
		fit: fitMatch, prefix: prefix, run: run,
	}, true
}

// noteEntries are the review's notes holding query: on changes, on
// selected lines and whose change is gone, then notes on other files.
func (app *app) noteEntries(query string) []*commandEntry {
	if utf8.RuneCountInString(query) < minTextQuery {
		return nil
	}
	var entries []*commandEntry
	add := func(place string, note string, run func()) {
		if entry, ok := hitEntry(sectionNotes, place, note, query, "note", run); ok {
			entries = append(entries, entry)
		}
	}
	show := func(index int, line int) func() {
		return func() {
			app.pushPlace(app.view.Place())
			app.view.ShowReviewIndex(index, line)
		}
	}
	reviewed := app.view.Review()
	placed := map[string]bool{}
	for index, file := range reviewed.Files {
		for change, note := range file.Notes {
			if note != "" {
				add(export.Location(file.Diff, file.Changes[change]), note, show(index, file.Changes[change].First))
			}
		}
		for _, note := range file.Placed {
			placed[note.ID] = true
			add(export.RangeLocation(note.RangeNote), note.Note, show(index, note.First))
		}
		for _, note := range file.Old {
			add(note.Where+" (gone)", note.Note, show(index, -1))
		}
	}
	for _, note := range reviewed.AllRangeNotes() {
		if placed[note.ID] {
			continue
		}
		location := navigate.Location{Path: note.Path, Line: note.First, Column: 1}
		add(export.RangeLocation(note), note.Note, func() { app.jump(location) })
	}
	return entries
}

// threadEntries are the pull request's threads with a comment holding
// query.
func (app *app) threadEntries(query string) []*commandEntry {
	if utf8.RuneCountInString(query) < minTextQuery || app.pull == nil || !app.pull.hasDiscussion {
		return nil
	}
	var entries []*commandEntry
	for _, thread := range app.pull.discussion.Threads {
		for _, comment := range thread.Comments {
			chosen := thread
			entry, ok := hitEntry(sectionThreads, threadPlace(&chosen), comment.Body, query,
				authorLabel(comment.Author, comment.Bot), func() { app.goToThread(&chosen) })
			if ok {
				entries = append(entries, entry)
				break
			}
		}
	}
	return entries
}
