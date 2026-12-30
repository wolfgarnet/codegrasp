package codeview

import (
	"github.com/wolfgarnet/pixframe/code"

	"github.com/wolfgarnet/codegrasp/review"
)

// Margin is text beside the lines of a file, as blame: who last changed
// them.
type Margin = code.Margin

// MarginLine is a line's text in the margin.
type MarginLine = code.MarginLine

// SetMargin shows a margin beside a file while it is on show, unified;
// nil hides it.
func (view *CodeView) SetMargin(file *review.File, margin *Margin) {
	view.margin, view.marginFile = margin, file
	view.showMargin()
}

func (view *CodeView) showMargin() {
	if view.file != nil && view.marginFile == view.file {
		view.code.SetMargin(view.margin)
		return
	}
	view.code.SetMargin(nil)
}

// MarginFile is the file the margin is for, nil for none.
func (view *CodeView) MarginFile() *review.File {
	if view.margin == nil {
		return nil
	}
	return view.marginFile
}
