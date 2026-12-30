package codeview

import (
	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/diff"

	"github.com/wolfgarnet/codegrasp/review"
)

// Request asks the host to navigate from an identifier: to its definition,
// or with References set, to the list of its uses. Path names the file as
// the diff or the source view does; Line is 1-based in the file as it is
// now; Column is a byte offset in the line.
type Request struct {
	Path       string
	Line       int
	Column     int
	References bool
}

// Place is where the view was, for going back to: a review file or a source
// file, and where in it.
type Place struct {
	fileIndex int
	// review is the review fileIndex is in: browsing shows the changes of
	// several commits, each its own review.
	review *review.Review
	source *review.File
	at     code.Place
}

// History is the back and forward stacks of navigation, as in a browser.
type History = code.Trail[Place]

// requestOf is the navigation request for a name in the code: its place in
// the file as it is now. ok is false for one on a removed line, which is in
// no file on disk.
func (view *CodeView) requestOf(name code.Name) (Request, bool) {
	if view.file == nil || name.Side == diff.Old {
		return Request{}, false
	}
	return Request{Path: view.file.Diff.NewPath, Line: name.Line + 1, Column: name.Start, References: name.Shift}, true
}

// hover asks the host whether a name can be navigated, and what of it.
func (view *CodeView) hover(name code.Name) (int, int, bool) {
	request, ok := view.requestOf(name)
	if !ok || view.OnHover == nil {
		return 0, 0, false
	}
	start, length, clickable := view.OnHover(request)
	return start, start + length, clickable
}

// navigate has the host go from a name pressed.
func (view *CodeView) navigate(name code.Name) {
	request, ok := view.requestOf(name)
	if !ok {
		view.Notices.Notify("Removed lines are in no file now, so they cannot be navigated from")
		return
	}
	if view.OnNavigate != nil {
		view.OnNavigate(request)
	}
}

// InSource reports whether a file outside the diff is on show.
func (view *CodeView) InSource() bool { return view.fileIndex < 0 && view.file != nil }

// ShowSource shows a file outside the diff, read-only. The review file left
// is remembered, so the review keys return to it.
func (view *CodeView) ShowSource(file *review.File) {
	if !view.InSource() && view.file != nil {
		view.reviewPlace = view.Place()
	}
	view.fileIndex = -1
	view.showFile(file)
}

// ShowSourceTop shows a file outside the diff with line (1-based) at the
// top, as it was in the file left.
func (view *CodeView) ShowSourceTop(file *review.File, line int) {
	if view.file != file {
		view.ShowSource(file)
	}
	index := LineOfNew(view.file.Diff.Lines, line)
	if index < 0 {
		return
	}
	state := view.stateAtTop()
	state.Line = view.lineOf(index, diff.New)
	view.code.SetState(state)
}

// TopLine is the new line number of the first line at the top of the
// view, 0 when there is none.
func (view *CodeView) TopLine() int {
	if view.file == nil {
		return 0
	}
	state, side := view.code.State(), diff.New
	if state.Old {
		side = diff.Old
	}
	for index := view.indexOf(side, state.Line); index >= 0 && index < len(view.file.Diff.Lines); index++ {
		if line := view.file.Diff.Lines[index]; line.On(diff.New) {
			return line.New
		}
	}
	return 0
}

// returnToReview goes back to the review file left for a source file.
func (view *CodeView) returnToReview() {
	if view.InSource() {
		view.Restore(view.reviewPlace)
	}
}

// Place is where the view is now, with the name last pressed or gone to.
func (view *CodeView) Place() Place {
	place := Place{fileIndex: view.fileIndex}
	if view.file == nil {
		return place
	}
	place.at = view.code.Place()
	if view.InSource() {
		place.source = view.file
	} else {
		place.review = view.review
	}
	return place
}

// Restore goes back to a place. A review file no longer in the review, as
// after a reload, is skipped to the nearest one.
func (view *CodeView) Restore(place Place) {
	if place.source != nil {
		if view.file != place.source {
			view.ShowSource(place.source)
		}
	} else {
		// While browsing, places are in the changes of several commits;
		// a review's place after a reload stays in the new review.
		if view.Browsing && place.review != nil && place.review != view.review {
			view.SetReview(place.review)
		}
		if len(view.review.Files) == 0 {
			return
		}
		index := min(max(place.fileIndex, 0), len(view.review.Files)-1)
		view.ShowFile(index)
		if view.OnFileShown != nil {
			view.OnFileShown(index)
		}
	}
	view.restore(place.at)
}

// SetHistory says whether there is somewhere to go back and forward to; the
// header shows the key for each way there is.
func (view *CodeView) SetHistory(back bool, forward bool) {
	view.canBack, view.canForward = back, forward
}

// ShowReviewLine shows the review file at index, scrolled to the line with
// new line number line, the identifier at column (bytes) and length marked.
func (view *CodeView) ShowReviewLine(index int, line int, column int, length int) {
	if index != view.fileIndex {
		view.ShowFile(index)
		if view.OnFileShown != nil {
			view.OnFileShown(index)
		}
	}
	view.revealNewLine(line, column, length)
}

// ShowReviewIndex shows the review file at index, scrolled to its diff line
// at lineIndex, marked as a jump's target.
func (view *CodeView) ShowReviewIndex(index int, lineIndex int) {
	if index != view.fileIndex {
		view.ShowFile(index)
		if view.OnFileShown != nil {
			view.OnFileShown(index)
		}
	}
	if lineIndex < 0 || lineIndex >= len(view.file.Diff.Lines) {
		return
	}
	side, line := view.sideOf(lineIndex)
	view.code.Mark(code.Piece{Side: side, Line: line})
}

// ShowSourceLine shows a file outside the diff scrolled to line (1-based),
// the identifier at column (bytes) and length marked.
func (view *CodeView) ShowSourceLine(file *review.File, line int, column int, length int) {
	if view.file != file {
		view.ShowSource(file)
	}
	view.revealNewLine(line, column, length)
}

func (view *CodeView) revealNewLine(line int, column int, length int) {
	if index := LineOfNew(view.file.Diff.Lines, line); index >= 0 {
		view.code.Mark(code.Piece{Line: view.lineOf(index, diff.New), Start: column, End: column + length})
	}
}

// LineOfNew is the index of the line with new line number number, or -1.
func LineOfNew(lines []diff.Line, number int) int {
	for index, line := range lines {
		if line.Kind != diff.Removed && line.New == number {
			return index
		}
	}
	return -1
}
