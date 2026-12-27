package review

import (
	"slices"
	"strings"
	"unicode"
)

// Tags are the marks written in a note's text as #words: "#auth",
// "#hot-path". A tag starts with a letter, so "#123" stays a pull
// request; tags are lowercase, each once, in the order written.
func Tags(text string) []string {
	var tags []string
	for _, word := range strings.Fields(text) {
		if tag, ok := tagOf(word); ok && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags
}

// tagOf reads a word as a tag, its trailing punctuation left out.
func tagOf(word string) (string, bool) {
	name, found := strings.CutPrefix(word, "#")
	if !found {
		return "", false
	}
	name = strings.TrimRightFunc(name, func(character rune) bool { return strings.ContainsRune(".,;:!?)", character) })
	runes := []rune(name)
	if len(runes) == 0 || !unicode.IsLetter(runes[0]) {
		return "", false
	}
	for _, character := range runes {
		if !unicode.IsLetter(character) && !unicode.IsDigit(character) && !strings.ContainsRune("-_/.", character) {
			return "", false
		}
	}
	return strings.ToLower(name), true
}

// Tags are the note's marks.
func (note RangeNote) Tags() []string { return Tags(note.Note) }

// MarkOnly says the note is tags and nothing else: a mark for the reader,
// left out of what a review exports and sends.
func (note RangeNote) MarkOnly() bool {
	words := strings.Fields(note.Note)
	for _, word := range words {
		if _, ok := tagOf(word); !ok {
			return false
		}
	}
	return len(words) > 0
}

// WithoutMarks are the notes that say more than tags.
func WithoutMarks(notes []RangeNote) []RangeNote {
	var kept []RangeNote
	for _, note := range notes {
		if !note.MarkOnly() {
			kept = append(kept, note)
		}
	}
	return kept
}
