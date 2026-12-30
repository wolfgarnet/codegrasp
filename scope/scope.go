// Package scope decides which unchanged lines stay visible around each change:
// the code unit the change sits in — a Go declaration, a JSON object or array,
// an indentation block — rather than a fixed number of lines.
//
// It only shapes the display. A change's identity, which decides whether a
// check survives a new revision, is computed separately and never widens with
// the context shown here.
package scope

import (
	"path"
	"slices"
	"strings"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/syntax/units"

	"github.com/wolfgarnet/codegrasp/review"
)

// Kind names a way of finding code units: one of pixframe's, Auto or Lines.
type Kind = units.Way

const (
	// Auto picks by file name and content: Go for .go files, JSON for
	// content that parses as JSON, indentation for everything else.
	Auto        Kind = ""
	Go               = units.Go
	JSON             = units.JSON
	Indentation      = units.Indentation
	// Lines finds no units: only fixed lines either side of a change.
	Lines Kind = "lines"
)

// Kinds lists the ways of finding units a configuration may name. It may
// name a language too, as typescript: see Valid.
var Kinds = []Kind{Go, JSON, Indentation, Lines}

// Valid says whether a file type is a kind or a language.
func Valid(kind Kind) bool {
	if slices.Contains(Kinds, kind) {
		return true
	}
	_, ok := syntax.Lookup(string(kind))
	return ok
}

// folding is how a file type finds units: a kind as itself, a language by
// its own finder.
func folding(kind Kind, name string) Kind {
	if slices.Contains(Kinds, kind) {
		return kind
	}
	language, _ := syntax.Lookup(string(kind))
	return units.WayFor(language, name)
}

// Settings tune the context.
type Settings struct {
	// Lines is how many unchanged lines stay either side of a change when no
	// unit encloses it, or its unit is over the cap and shows only in part.
	Lines int
	// Always is how many unchanged lines stay either side of every change,
	// even inside a unit, so a change at the edge of a small unit still
	// shows its neighbours.
	Always int
	// GoMaxLines caps a Go declaration shown whole; a longer one shows its
	// first and last line and Lines around the change.
	GoMaxLines int
	// JSONMaxLines caps the JSON container shown: the innermost one around
	// the change, widened a level at a time while the wider one fits.
	JSONMaxLines int
	// BracketsMaxLines caps a TypeScript, JavaScript or CSS unit shown
	// whole: the innermost one around the change, widened a level at a
	// time while the wider one fits.
	BracketsMaxLines int
	// IndentationMaxLines caps an indentation block shown whole.
	IndentationMaxLines int
	// TabWidth is the width of a tab when measuring indentation.
	TabWidth int
	// FileTypes maps file-name patterns to a kind or a language, overriding
	// Auto. A pattern with a slash matches the whole path, otherwise just
	// the base name.
	FileTypes map[string]Kind
	// ColourMaxBytes is the size over which a file stays uncoloured.
	ColourMaxBytes int
}

// DefaultSettings are the built-in defaults.
var DefaultSettings = Settings{
	Lines:               6,
	Always:              2,
	GoMaxLines:          150,
	JSONMaxLines:        40,
	BracketsMaxLines:    150,
	IndentationMaxLines: 40,
	TabWidth:            4,
	ColourMaxBytes:      syntax.DefaultMaxBytes,
}

// limits are the settings as the finder takes them.
func (settings Settings) limits() units.Limits {
	return units.Limits{
		Go:          settings.GoMaxLines,
		JSON:        settings.JSONMaxLines,
		Brackets:    settings.BracketsMaxLines,
		Indentation: settings.IndentationMaxLines,
		TabWidth:    settings.TabWidth,
	}
}

// Apply sets file.Keep from the units around each of its changes, and
// colours the file as its fileTypes pattern says when that names a
// language, else as its name and content suggest.
func Apply(file *review.File, settings Settings) {
	file.Keep = []review.Range{}
	if file.Diff.Binary {
		return
	}
	oldSide, newSide := file.Diff.Text(diff.Old), file.Diff.Text(diff.New)
	kind := Detect(file.Diff, newSide, oldSide, settings.FileTypes)
	file.Colour(Language(file.Diff, newSide, oldSide, settings.FileTypes), settings.ColourMaxBytes)
	if len(file.Changes) == 0 {
		return
	}
	oldFinder := units.NewFinder(kind, oldSide.Source, settings.limits())
	newFinder := units.NewFinder(kind, newSide.Source, settings.limits())

	for _, change := range file.Changes {
		complete := true
		found := false
		for _, side := range []struct {
			side   diff.Text
			finder *units.Finder
		}{{oldSide, oldFinder}, {newSide, newFinder}} {
			first, last, ok := linesOnSide(side.side, change)
			if !ok {
				continue
			}
			spans, whole := side.finder.Around(first, last)
			if len(spans) > 0 {
				found = true
			}
			complete = complete && whole
			for _, unit := range spans {
				file.Keep = append(file.Keep, review.Range{
					First: side.side.Lines[unit.First],
					Last:  side.side.Lines[unit.Last],
				})
			}
		}
		around := settings.Always
		if !found || !complete {
			around = max(around, settings.Lines)
		}
		file.Keep = append(file.Keep, review.Range{First: change.First - around, Last: change.Last + around})
	}
}

// linesOnSide is the range of the change's lines that the side has.
func linesOnSide(side diff.Text, change review.Change) (int, int, bool) {
	first, last := -1, -1
	for index := change.First; index <= change.Last; index++ {
		if line := side.Index[index]; line >= 0 {
			if first < 0 {
				first = line
			}
			last = line
		}
	}
	return first, last, first >= 0
}

// Detect picks the kind for a file: a matching FileTypes pattern first, then
// Go and JSON by extension, brackets for a TypeScript, JavaScript or CSS
// name, JSON by content, then indentation.
func Detect(file *diff.File, newSide diff.Text, oldSide diff.Text, fileTypes map[string]Kind) Kind {
	name := file.Path()
	if kind, ok := matchFileType(name, fileTypes); ok {
		return folding(kind, name)
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".go":
		return Go
	case ".json", ".jsonc":
		return JSON
	}
	switch kind := units.WayFor(syntax.Guess(name, ""), name); kind {
	case units.Script, units.ScriptJSX, units.CSS, units.SCSS:
		return kind
	}
	if syntax.IsJSON(sourceOf(file, newSide, oldSide)) {
		return JSON
	}
	return Indentation
}

// Language picks the colours for a file: the language a matching FileTypes
// pattern names, else the one its name and content suggest. A pattern
// naming indentation or lines says nothing about colours.
func Language(file *diff.File, newSide diff.Text, oldSide diff.Text, fileTypes map[string]Kind) syntax.Language {
	if kind, ok := matchFileType(file.Path(), fileTypes); ok && kind != Indentation && kind != Lines {
		if language, found := syntax.Lookup(string(kind)); found {
			return language
		}
	}
	return syntax.Guess(file.Path(), sourceOf(file, newSide, oldSide))
}

// sourceOf is the side a file is known by: the new one, or the old one of a
// deleted file.
func sourceOf(file *diff.File, newSide diff.Text, oldSide diff.Text) string {
	if file.Status == diff.DeletedFile {
		return oldSide.Source
	}
	return newSide.Source
}

// matchFileType finds the pattern matching name. When several match, the
// longest pattern wins, so a specific pattern beats a general one whatever
// order a map hands them out in. A bare extension counts as the pattern it
// stands for; when both are given, the one written out wins.
func matchFileType(name string, fileTypes map[string]Kind) (Kind, bool) {
	best, bestWritten := "", ""
	var kind Kind
	for written, patternKind := range fileTypes {
		pattern := Pattern(written)
		if !Matches(pattern, name) {
			continue
		}
		better := len(pattern) > len(best)
		if len(pattern) == len(best) {
			// Ties go the same way every time: written out, then by name.
			outWritten, bestOut := written == pattern, bestWritten == best
			better = (outWritten && !bestOut) || (outWritten == bestOut && pattern+written < best+bestWritten)
		}
		if better {
			best, bestWritten, kind = pattern, written, patternKind
		}
	}
	return kind, best != ""
}

// Pattern is a file-type pattern as matched: a bare extension, ".pxlvl",
// stands for every file ending in it, "*.pxlvl". Anything else is as
// written, trimmed.
func Pattern(written string) string {
	pattern := strings.TrimSpace(written)
	if len(pattern) > 1 && strings.HasPrefix(pattern, ".") && !strings.ContainsAny(pattern, "/*?[") {
		return "*" + pattern
	}
	return pattern
}

// Matches says whether a file-name pattern matches a path: a pattern with a
// slash matches the path from the repository root, one without just the
// file name.
func Matches(pattern string, name string) bool {
	target := path.Base(name)
	if strings.Contains(pattern, "/") {
		target = name
	}
	matched, err := path.Match(pattern, target)
	return err == nil && matched
}
