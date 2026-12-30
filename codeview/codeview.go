// Package codeview shows a review's files, one at a time. The code and its
// changes are shown by pixframe's code.View; what reviewing adds is here:
// changes checked off, the groups they are in, notes and threads, the header
// and footer, the review's keys and the context menu.
package codeview

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/notice"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/codegrasp/export"
	"github.com/wolfgarnet/codegrasp/review"
	"github.com/wolfgarnet/codegrasp/themes"
)

// CodeView shows the files of a review one at a time.
type CodeView struct {
	widget *widget.Widget
	// code shows the file: what reading code and its changes needs is its.
	code *code.View
	// scaling is the code's scale, which follows the face's size from the
	// one it began with.
	scaling  *widgets.Scaling
	faceSize float64
	face     *text.GoTextFace
	theme    themes.Theme
	scale    float64

	characterWidth float64
	lineHeight     float64
	textOffset     float64 // from a row's top to the text's top, centring it

	folds FoldSettings

	review    *review.Review
	fileIndex int
	file      *review.File
	// texts are the sides of the file, by diff.Side: they tell the lines of
	// each from the lines of its diff.
	texts [2]diff.Text

	drawOptions text.DrawOptions

	// Notices are the notice and problem the footer shows. The view sets
	// the problem when a check doesn't save, and clears it when the next
	// one does.
	Notices *notice.Board

	// OnFileShown fires when the view moves to another file by itself, so the
	// host can follow it in its file list.
	OnFileShown func(index int)
	// OnProgress fires when a change in file is checked or unchecked.
	OnProgress func(file *review.File)
	// OnReload fires when the reviewer asks to reload; the host loads and
	// hands the result to SetReview.
	OnReload func()
	// OnEditNote fires when the reviewer asks to write or edit the note on a
	// change; the host shows an editor and calls Refresh when it is saved.
	OnEditNote func(file *review.File, change int)
	// OnEditRangeNote fires on a click on a note on selected lines: the
	// file and the index of the note in its Placed.
	OnEditRangeNote func(file *review.File, index int)
	// OnEditOldNote fires on a click on a note whose change is gone: the
	// file and the index of the note in its Old.
	OnEditOldNote func(file *review.File, index int)
	// OnNoteSelection fires on c with a selection, to note its lines.
	OnNoteSelection func()
	// OnExport fires when the reviewer asks to export the notes.
	OnExport func()

	// Suspended stops the view taking keys, while the host's editor has them.
	Suspended bool

	// noteKey opens the note editor when c comes up. See handleNoteKey.
	noteKey releaseTrigger

	// OnCopy fires with text to put on the clipboard and a description of it
	// for the footer.
	OnCopy func(text string, description string)
	// OnFind fires when the reviewer asks to search; the host shows a search
	// input and feeds it to SetSearch and StepMatch.
	OnFind func()

	// search is the text searched for, and lastSearch the last one, kept for
	// F3 after the search closes; match is the hit stepped to, from 1, or 0.
	search     string
	lastSearch string
	match      int

	// OnNavigate fires on Ctrl+click on code (Ctrl+Shift+click for
	// references); the host looks the identifier up and shows the result
	// with ShowReviewLine, ShowSourceLine or a list of its own.
	OnNavigate func(request Request)
	// OnBack fires when the reviewer asks to go back from a navigation, and
	// OnForward to return to where back came from.
	OnBack    func()
	OnForward func()
	// OnHover asks the host whether the identifier at a place can be
	// navigated, while Ctrl is held over code: its byte span and whether a
	// click would do something (References set when Shift is held too).
	OnHover func(request Request) (start int, length int, clickable bool)
	// hiddenNotes are notes an annotation already shows, by file and change.
	hiddenNotes map[*review.File]map[int]bool
	// rangeStates say which notes on selected lines were posted, by id.
	rangeStates map[string]RangeNoteState
	// annotations are what the app put under lines, per file.
	annotations map[*review.File][]Annotation
	// margin is what is beside the lines of marginFile.
	margin     *Margin
	marginFile *review.File
	// marked is the line last pressed in another file, marked again when it
	// shows.
	marked markedLine
	// mouse is where the mouse was last, while the view had it.
	mouse image.Point
	// ExtraHelp are keys the app adds to the footer's help line.
	ExtraHelp []HelpKey
	// OnContextMenu gives the entries for a right-click on a target; none
	// means no menu.
	OnContextMenu func(target Target) []MenuItem
	// menu is the context menu while it is open.
	menu *menu
	// OnSendReview fires on Ctrl+S, to send the notes as a review.
	OnSendReview func()
	// OnPullList fires when p is released, to list pull requests.
	OnPullList func()
	// OnDescription fires on i, to show or hide what the review is about:
	// the pull request's description.
	OnDescription func()
	// OnDiscussion fires on d, to show or hide everything said on the
	// review: comments, reviews and threads.
	OnDiscussion func()
	// OnStepThread fires on . and , to go to the next or previous
	// unresolved review thread: direction is 1 or -1.
	OnStepThread func(direction int)
	// OnAsk fires when the reviewer asks the AI about the change in focus
	// (a), with the selected text if any.
	OnAsk func(file *review.File, change int, selection string)
	// askKey and pullListKey open the question on a and the pull request
	// list on p when the key comes up, as noteKey does.
	askKey, pullListKey releaseTrigger
	// OnStepCommit fires on < and > to review the previous or next commit
	// of the range.
	OnStepCommit func(direction int)
	// OnGroups is g, listing the changes by group or by file, and with
	// regroup, Shift+G, grouping them by what they do.
	OnGroups func(regroup bool)
	// OnFilesByPackage is P, listing the files under their packages or in
	// one list.
	OnFilesByPackage func()
	// OnActivity is A, showing what the team did over time.
	OnActivity func()
	// OnBrowse is B, switching between reviewing and browsing the
	// repository.
	OnBrowse func()
	// OnHistory is L while browsing, the branch's history, and F, the
	// history of the file or folder picked (path true).
	OnHistory func(path bool)
	// OnBlame is b while browsing: the margin of who changed each line.
	OnBlame func()
	// OnMarks is M while browsing: the marks and notes in the left pane.
	OnMarks func()
	// OnRequest is R while browsing, when the key comes up: a change
	// request on the selection, or the requests listed.
	OnRequest  func()
	requestKey releaseTrigger
	// OnOutline is O while browsing, the module's Go declarations in the
	// left pane, and o, those of the file on show (file true).
	OnOutline func(file bool)
	// OnGraph is a graph asked for while browsing: G the calls of the
	// function at FocusLine, I the module's imports, T the types of the
	// package on show.
	OnGraph func(kind Graph)
	// OnMarkdown is m: a Markdown file rendered, or as its source or
	// diff.
	OnMarkdown func()
	// OnMarginHover tells of the margin's run under the mouse, "" when it
	// leaves them; OnMarginClick of a click on one, at a line number.
	OnMarginHover func(key string)
	OnMarginClick func(key string, line int)
	// Browsing turns the review's keys off: the files shown are read, not
	// reviewed. SourceTag, when set, is what the header says of a file
	// outside the diff in place of "not in the diff".
	Browsing  bool
	SourceTag string
	// Stepper, when set, steps between changes in its own order: n, N, u,
	// Space and x ask it first, and step through the files only when it
	// reports false.
	Stepper func(direction int, unchecked bool) bool
	// OnGroupMark, when set, says how a change shows for the group in
	// focus: a bar beside it, or its code dimmed as outside the group.
	OnGroupMark func(file *review.File, change int) GroupMark
	// OnGroupZoom is - and +: broader groups (-1) or finer (1).
	OnGroupZoom func(direction int)
	// OnGroupOverview is o: every group at a glance, in a modal.
	OnGroupOverview func()
	// scope names the commit reviewed in the header, or "" for the range.
	scope string
	// canBack and canForward say whether there is somewhere to go back
	// and forward to, for the header.
	canBack    bool
	canForward bool
	// reviewPlace is the review file left for a source file, returned to by
	// the review keys.
	reviewPlace Place
	// status is shown at the right of the footer, such as indexing progress.
	status string
}

// FoldSettings say what stays visible around changes.
type FoldSettings struct {
	// Context is how many unchanged lines stay visible next to a change in a
	// file without Keep ranges.
	Context int
	// Minimum is the fewest lines worth folding; shorter runs stay open,
	// since a fold row costs a row of its own.
	Minimum int
}

// Settings shape the view.
type Settings struct {
	Folds    FoldSettings
	TabWidth int
	// Split starts the view in the side-by-side layout.
	Split bool
	// Theme colours the view, and the window around it.
	Theme themes.Theme
}

// DefaultSettings are the view's built-in settings.
var DefaultSettings = Settings{Folds: FoldSettings{Context: 6, Minimum: 4}, TabWidth: 4, Theme: themes.Dark}

// New makes a view over a review. scale multiplies every size, for HiDPI.
func New(reviewed *review.Review, face *text.GoTextFace, scale float64, settings Settings, options ...widget.WidgetOpt) *CodeView {
	view := &CodeView{
		widget:    widget.NewWidget(options...),
		face:      face,
		faceSize:  face.Size,
		theme:     settings.Theme,
		scale:     scale,
		folds:     settings.Folds,
		review:    reviewed,
		fileIndex: -1,
		Notices:   &notice.Board{},
	}
	view.scaling = widgets.NewScaling(scale, func(float64) (text.Face, text.Face) { return view.face, view.face })
	view.code = code.New(widgets.Kit{Theme: &view.theme.Theme, Scale: scale, Scaling: view.scaling})
	view.code.TabWidth = max(1, settings.TabWidth)
	view.code.Selecting = code.ByText
	view.code.SetSplit(settings.Split)
	view.code.Keys = func() bool { return false } // the review's keys are the view's own
	view.connect()
	view.measure()
	return view
}

// connect has the code tell of what is done in it, and draw as the review
// wants it.
func (view *CodeView) connect() {
	shown := view.code
	shown.Colour, shown.Style = view.codeColour, view.codeStyle
	shown.Palette = view.palette
	shown.OnFolds = view.keepFolds
	shown.OnNote = view.pressNote
	shown.OnHover, shown.OnNavigate = view.hover, view.navigate
	shown.OnBack = func() {
		if view.OnBack != nil {
			view.OnBack()
		}
	}
	shown.OnForward = func() {
		if view.OnForward != nil {
			view.OnForward()
		}
	}
	shown.OnMarginHover = func(key string) {
		if view.OnMarginHover != nil {
			view.OnMarginHover(key)
		}
	}
	shown.OnMarginClick = func(key string, line int) {
		if view.OnMarginClick != nil {
			view.OnMarginClick(key, line+1)
		}
	}
	shown.OnMenuAt = func(spot code.Spot, point image.Point) { view.openMenu(view.targetOf(spot), point, true) }
	shown.TakePress = view.takePress
	shown.Decoration = &code.Decoration{Beside: view.drawBeside, Behind: view.drawBehind, Fades: view.fades, Tick: view.tick}
}

// GetWidget is part of ebitenui's widget interface.
func (view *CodeView) GetWidget() *widget.Widget { return view.widget }

// SetLocation is part of ebitenui's widget interface.
func (view *CodeView) SetLocation(rect image.Rectangle) {
	view.widget.Rect = rect
	view.code.SetLocation(view.layout().body)
}

// PreferredSize is part of ebitenui's widget interface; the view wants
// whatever room the layout gives it.
func (view *CodeView) PreferredSize() (int, int) {
	return int(400 * view.scale), int(300 * view.scale)
}

// Validate is part of ebitenui's widget interface.
func (view *CodeView) Validate() {}

// ShowFile switches to the file at index in the review.
func (view *CodeView) ShowFile(index int) {
	if index == view.fileIndex || index < 0 || index >= len(view.review.Files) {
		return
	}
	view.fileIndex = index
	view.showFile(view.review.Files[index])
}

// showFile shows a file, from the review or a source file, at its first
// change, or its top.
func (view *CodeView) showFile(file *review.File) {
	if view.file != nil && view.HasMarkedLine() {
		side, line, _, _ := view.code.PickedOn()
		view.marked = markedLine{file: view.file, side: side, line: line}
	}
	view.file = file
	view.texts = [2]diff.Text{diff.New: file.Diff.Text(diff.New), diff.Old: file.Diff.Text(diff.Old)}
	view.present()
	if view.marked.file == file {
		view.code.PickOn(view.marked.side, view.marked.line, view.marked.line)
		view.code.SetState(view.stateAtTop())
	}
	view.code.GoToChange(0)
}

// markedLine is the line last pressed in a file.
type markedLine struct {
	file *review.File
	side diff.Side
	line int
}

// present gives the code the file on show and all that goes with it: its
// folds, notes and margin. It is then at its top.
func (view *CodeView) present() {
	spans := view.file.Spans
	if spans == nil {
		spans = [][]syntax.Span{} // plain, rather than coloured by the code
	}
	view.code.Decoration.Room = checkRoom
	if view.InSource() {
		view.code.Decoration.Room = 0 // nothing to check
	}
	view.code.SetDiff(view.file.Diff, code.DiffOptions{Spans: spans, Keep: view.keptLines(), MinFold: max(1, view.folds.Minimum)})
	view.match = 0
	view.code.SetState(view.stateAtTop())
	view.showNotes()
	view.showMargin()
}

// stateAtTop is the code's state at the top of the file, with the folds the
// reviewer opened in it.
func (view *CodeView) stateAtTop() code.State {
	state := code.State{Split: view.code.Split(), Notes: view.code.State().Notes}
	for index, open := range view.file.Expanded {
		if line := view.lineOf(index, diff.New); open && line >= 0 {
			state.Opened = append(state.Opened, line)
		}
	}
	return state
}

// keepFolds keeps the folds opened in the file, which has them when it is
// shown again, and after a reload.
func (view *CodeView) keepFolds() {
	clear(view.file.Expanded)
	for _, line := range view.code.State().Opened {
		view.file.Expanded[view.indexOf(diff.New, line)] = true
	}
}

// keptLines are the unchanged lines that stay visible: those the file keeps,
// or else some around each change.
func (view *CodeView) keptLines() []code.Lines {
	ranges := view.file.Keep
	if ranges == nil {
		for _, change := range view.file.Changes {
			ranges = append(ranges, review.Range{First: change.First - view.folds.Context, Last: change.Last + view.folds.Context})
		}
	}
	kept := []code.Lines{}
	for _, lines := range ranges {
		for index := max(0, lines.First); index <= min(lines.Last, len(view.file.Diff.Lines)-1); index++ {
			side, line := view.sideOf(index)
			kept = append(kept, code.Lines{Side: side, First: line, Last: line})
		}
	}
	return kept
}

// lineOf is a line of the diff as a line of a side, from 0; -1 when it isn't
// on it.
func (view *CodeView) lineOf(index int, side diff.Side) int {
	if index < 0 || index >= len(view.texts[side].Index) {
		return -1
	}
	return view.texts[side].Index[index]
}

// sideOf is a line of the diff as a line of the side it is on, the new one
// for a line on both.
func (view *CodeView) sideOf(index int) (diff.Side, int) {
	if line := view.lineOf(index, diff.New); line >= 0 {
		return diff.New, line
	}
	return diff.Old, view.lineOf(index, diff.Old)
}

// indexOf is a line of a side as a line of the diff, -1 for none.
func (view *CodeView) indexOf(side diff.Side, line int) int {
	if line < 0 || line >= len(view.texts[side].Lines) {
		return -1
	}
	return view.texts[side].Lines[line]
}

// Review is the review on show.
func (view *CodeView) Review() *review.Review { return view.review }

// File is the file shown, or nil.
func (view *CodeView) File() *review.File { return view.file }

// SetReview replaces the review, as after a reload, keeping the reviewer's
// place: the same file by path (or the one now at its position), the same
// change by identity, else the same scroll position.
func (view *CodeView) SetReview(reviewed *review.Review) {
	path, changeID := "", ""
	previousIndex, place := view.fileIndex, view.code.Place()
	if view.file != nil {
		path = view.file.Diff.Path()
		if current := view.Current(); current >= 0 {
			changeID = view.file.Changes[current].ID
		}
	}

	view.review = reviewed
	view.file, view.fileIndex = nil, -1
	if len(reviewed.Files) == 0 {
		view.code.SetText("", "")
		return
	}
	index := min(max(previousIndex, 0), len(reviewed.Files)-1)
	for candidate, file := range reviewed.Files {
		if file.Diff.Path() == path {
			index = candidate
			break
		}
	}
	view.ShowFile(index)
	if view.file.Diff.Path() == path {
		place.Change = -1
		view.restore(place)
		for candidate, change := range view.file.Changes {
			if change.ID == changeID {
				view.code.GoToChange(candidate)
				break
			}
		}
	}
	if view.OnFileShown != nil {
		view.OnFileShown(index)
	}
}

// restore goes back to a place in the file on show, its folds staying as they
// are now.
func (view *CodeView) restore(place code.Place) {
	place.State.Opened = view.stateAtTop().Opened
	view.code.Restore(place)
}

// SetScope names the commit reviewed in the header; "" for the whole range.
func (view *CodeView) SetScope(scope string) { view.scope = scope }

// SetStatus sets the text at the right of the footer; "" clears it.
func (view *CodeView) SetStatus(status string) { view.status = status }

// Status is the status line's text.
func (view *CodeView) Status() string { return view.status }

// FileIndex is the file on show, or -1 for a file outside the diff.
func (view *CodeView) FileIndex() int { return view.fileIndex }

// Current is the change in focus in the file on show, -1 for none.
func (view *CodeView) Current() int {
	if view.file == nil {
		return -1
	}
	return view.code.Change()
}

// Refresh shows the file anew where it is, after something shown with it has
// changed, such as a note. What was selected no longer is.
func (view *CodeView) Refresh() {
	if view.file == nil {
		return
	}
	place := view.code.Place()
	view.present()
	view.restore(place)
}

// SetTheme colours the view with theme from the next frame.
func (view *CodeView) SetTheme(theme themes.Theme) { view.theme = theme }

// SetSplit chooses the side-by-side layout, or unified.
func (view *CodeView) SetSplit(split bool) { view.code.SetSplit(split) }

// Split reports whether the reviewer chose the side-by-side layout.
func (view *CodeView) Split() bool { return view.code.Split() }

// SetFolds changes how unchanged lines fold.
func (view *CodeView) SetFolds(folds FoldSettings) {
	view.folds = folds
	view.Refresh()
}

// SetTabWidth changes the columns a tab spans.
func (view *CodeView) SetTabWidth(width int) {
	view.code.TabWidth = max(1, width)
	view.Refresh()
}

// Face is the face the code is drawn with.
func (view *CodeView) Face() *text.GoTextFace { return view.face }

// SetFace draws with another size of the face, as when the text is zoomed.
func (view *CodeView) SetFace(face *text.GoTextFace) {
	if face == nil || face == view.face {
		return
	}
	view.face = face
	view.measure()
	view.scaling.Set(view.scale * face.Size / view.faceSize)
	view.code.SetLocation(view.layout().body)
}

// measure works out the sizes the header, footer and menu draw by.
func (view *CodeView) measure() {
	view.characterWidth = text.Advance("0", view.face)
	view.lineHeight = math.Round(view.face.Size * 1.5)
	metrics := view.face.Metrics()
	view.textOffset = math.Round((view.lineHeight - (metrics.HAscent + metrics.HDescent)) / 2)
}

// layout is where the parts are, from the top.
type layout struct {
	header image.Rectangle
	body   image.Rectangle
	footer image.Rectangle
}

func (view *CodeView) layout() layout {
	rect := view.widget.Rect
	top := min(rect.Min.Y+int(view.lineHeight*1.6), rect.Max.Y)
	bottom := max(rect.Max.Y-int(view.lineHeight*1.4), top)
	return layout{
		header: image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, top),
		body:   image.Rect(rect.Min.X, top, rect.Max.X, bottom),
		footer: image.Rect(rect.Min.X, bottom, rect.Max.X, rect.Max.Y),
	}
}

// visibleRows is about how many rows show, for a page of them.
func (view *CodeView) visibleRows() int {
	return int(float64(view.layout().body.Dy()) / view.lineHeight)
}

// navigation -------------------------------------------------------------

// step moves to the next (direction 1) or previous (-1) change, crossing into
// the next file that has changes. With unchecked set it skips checked ones.
func (view *CodeView) step(direction int, unchecked bool) {
	view.returnToReview()
	if view.Stepper != nil && view.Stepper(direction, unchecked) {
		return
	}
	fileIndex, change := view.fileIndex, view.Current()
	for visited := 0; visited <= len(view.review.Files); {
		file := view.review.Files[fileIndex]
		for change += direction; change >= 0 && change < len(file.Changes); change += direction {
			if !unchecked || !file.Checked[change] {
				view.goTo(fileIndex, change)
				return
			}
		}
		fileIndex = (fileIndex + direction + len(view.review.Files)) % len(view.review.Files)
		visited++
		if direction > 0 {
			change = -1
		} else {
			change = len(view.review.Files[fileIndex].Changes)
		}
	}
}

// ToggleCurrent checks or unchecks the change in focus. Checked, it is
// done with: on to the next unchecked change, as x goes. Unchecked, it
// stays, to be looked at again.
func (view *CodeView) ToggleCurrent() {
	if view.Current() < 0 {
		return
	}
	current := view.Current()
	checked := !view.file.Checked[current]
	view.setChecked(current, checked)
	if checked {
		view.step(1, true)
	}
}

// FocusChange shows the review's file at fileIndex with its change in
// focus, as stepping to it does.
func (view *CodeView) FocusChange(fileIndex int, change int) {
	view.returnToReview()
	view.goTo(fileIndex, change)
}

func (view *CodeView) goTo(fileIndex int, change int) {
	if fileIndex != view.fileIndex {
		view.ShowFile(fileIndex)
		if view.OnFileShown != nil {
			view.OnFileShown(fileIndex)
		}
	}
	view.code.GoToChange(change)
}

func (view *CodeView) stepFile(direction int) {
	view.returnToReview()
	count := len(view.review.Files)
	if count == 0 {
		return
	}
	index := (view.fileIndex + direction + count) % count
	view.ShowFile(index)
	if view.OnFileShown != nil {
		view.OnFileShown(index)
	}
}

func (view *CodeView) setChecked(change int, checked bool) {
	if view.Browsing || view.file.Checked[change] == checked {
		return // a commit browsed is read, not reviewed
	}
	if err := view.review.SetChecked(view.file, change, checked); err != nil {
		view.Notices.SetProblem("Not saved: " + err.Error())
	} else {
		view.Notices.SetProblem("")
	}
	if view.OnProgress != nil {
		view.OnProgress(view.file)
	}
}

// CheckChanges checks some changes of a file, or unchecks them, with one
// progress event at the end.
func (view *CodeView) CheckChanges(file *review.File, changes []int, checked bool) {
	view.Notices.SetProblem("")
	if err := view.review.SetCheckedMany(file, changes, checked); err != nil {
		view.Notices.SetProblem("Not saved: " + err.Error())
	}
	if view.OnProgress != nil {
		view.OnProgress(file)
	}
}

// CheckFile checks every change of a file, or unchecks every one, with one
// progress event at the end.
func (view *CodeView) CheckFile(file *review.File, checked bool) {
	view.Notices.SetProblem("")
	all := make([]int, len(file.Changes))
	for change := range all {
		all[change] = change
	}
	if err := view.review.SetCheckedMany(file, all, checked); err != nil {
		view.Notices.SetProblem("Not saved: " + err.Error())
	}
	if view.OnProgress != nil {
		view.OnProgress(file)
	}
}

// ToggleFile checks a whole file, or unchecks it when it is all checked.
func (view *CodeView) ToggleFile(file *review.File) {
	if len(file.Changes) == 0 {
		return
	}
	view.CheckFile(file, !file.Done())
}

// input ------------------------------------------------------------------

// Update is part of ebitenui's widget interface.
func (view *CodeView) Update(updateObject *widget.UpdateObject) {
	view.widget.Update(updateObject)
	view.Notices.Tick()
	if view.handleMenu() {
		view.noteKey.cancel()
		view.askKey.cancel()
		view.pullListKey.cancel()
		view.requestKey.cancel()
		return // the open menu has the mouse and keys
	}
	if !view.Suspended && view.handleFileless() {
		return
	}
	if !view.Browsing {
		view.handlePullListKey()
	}
	if view.file == nil {
		return
	}
	view.handleMenuKey()
	if view.menu != nil {
		return
	}
	if !view.Browsing {
		view.handleNoteKey()
		view.handleAskKey()
	} else {
		if view.InSource() {
			view.handleNoteKey() // notes and marks on the files browsed
		}
		if view.requestKey.update('R', !view.Suspended) && !view.Suspended && view.OnRequest != nil {
			view.OnRequest()
		}
	}
	if !view.Suspended {
		view.mouse = image.Pt(ebiten.CursorPosition())
		view.handleKeys()
	}
	if view.file != nil {
		view.code.Update(updateObject)
	}
}

// handleFileless handles the keys that work with no file on show. They come
// before the check for a file: a commit with nothing to show must not trap
// the reviewer in it. It reports whether the commit changed.
func (view *CodeView) handleFileless() bool {
	if typed('B') && view.OnBrowse != nil {
		view.OnBrowse()
		return true
	}
	if view.Browsing {
		// < and > step the commits of the history.
		switch {
		case typed('<') && view.OnStepCommit != nil:
			view.OnStepCommit(-1)
			return true
		case typed('>') && view.OnStepCommit != nil:
			view.OnStepCommit(1)
			return true
		}
		return false
	}
	switch {
	case typed('r') && view.OnReload != nil:
		view.OnReload()
	case typed('i') && view.OnDescription != nil:
		view.OnDescription()
	case typed('d') && view.OnDiscussion != nil:
		view.OnDiscussion()
	case typed('o') && view.OnGroupOverview != nil:
		view.OnGroupOverview()
	case typed('.') && view.OnStepThread != nil:
		view.OnStepThread(1)
	case typed(',') && view.OnStepThread != nil:
		view.OnStepThread(-1)
	case typed('<') && view.OnStepCommit != nil:
		view.OnStepCommit(-1)
		return true
	case typed('>') && view.OnStepCommit != nil:
		view.OnStepCommit(1)
		return true
	}
	return false
}

func (view *CodeView) handleKeys() {
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	page := max(1, view.visibleRows()-3)

	// With Control (or Command) held, letters are shortcuts, not the
	// review keys: Ctrl+X must not mark a change reviewed.
	// + and - are matched by character: they sit on different keys per
	// layout.
	if view.Browsing {
		view.handleBrowseKeys(shift, page)
		return
	}
	if view.OnGroupZoom != nil && (typed('-') || typed('+')) {
		view.OnGroupZoom(map[bool]int{true: -1, false: 1}[typed('-')])
		return
	}
	if typed('/') && view.OnFind != nil {
		view.OnFind()
		return
	}
	// [ and ] come before the Control check: AltGr, which types them on
	// many layouts, reads as Control+Alt on some systems.
	if typed(']') {
		view.StepFile(1)
		return
	}
	if typed('[') {
		view.StepFile(-1)
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		if shift {
			view.FindAgain(-1)
		} else {
			view.FindAgain(1)
		}
		return
	}
	// F7 steps changes, as diff tools do.
	if repeating(ebiten.KeyF7) {
		if shift {
			view.StepChange(-1)
		} else {
			view.StepChange(1)
		}
		return
	}
	// Alt+Left or Backspace goes back, Alt+Right forward; checked before the
	// arrow keys scroll.
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt)
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) || (alt && inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft)) {
		if view.OnBack != nil {
			view.OnBack()
		}
		return
	}
	if alt && inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		if view.OnForward != nil {
			view.OnForward()
		}
		return
	}
	if controlPressed() {
		if inpututil.IsKeyJustPressed(ebiten.KeyF) && view.OnFind != nil {
			view.OnFind()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyS) && view.OnSendReview != nil {
			view.OnSendReview()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyC) {
			if shift {
				view.copyChangeMarkdown()
			} else {
				view.copy()
			}
		}
		return
	}

	// j k h l stay physical keys: they are kept for where they sit, not for
	// their letters. The letters named for what they do are matched typed.
	switch {
	case repeating(ebiten.KeyJ), repeating(ebiten.KeyArrowDown):
		view.code.Scroll(2, 0)
	case repeating(ebiten.KeyK), repeating(ebiten.KeyArrowUp):
		view.code.Scroll(-2, 0)
	case repeating(ebiten.KeyPageDown):
		view.code.Scroll(page, 0)
	case repeating(ebiten.KeyPageUp):
		view.code.Scroll(-page, 0)
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		view.ScrollToTop()
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		view.ScrollToEnd()
	case repeating(ebiten.KeyH), repeating(ebiten.KeyArrowLeft):
		view.code.Scroll(0, -4)
	case repeating(ebiten.KeyL), repeating(ebiten.KeyArrowRight):
		view.code.Scroll(0, 4)
	case typed('n'):
		view.StepChange(1)
	case typed('N'):
		view.StepChange(-1)
	case typed('u'):
		view.StepUnreviewed()
	case shift && inpututil.IsKeyJustPressed(ebiten.KeySpace):
		view.ToggleFile(view.file)
	case inpututil.IsKeyJustPressed(ebiten.KeySpace):
		view.ToggleCurrent()
	case typed('x'), inpututil.IsKeyJustPressed(ebiten.KeyEnter):
		view.ReviewAndNext()
	case typed('e'):
		view.ToggleAllFolds()
	case typed('t'):
		view.ToggleAllAnnotations()
	case typed('s'):
		view.SetSplit(!view.Split())
	case typed('g') && view.OnGroups != nil:
		view.OnGroups(false)
	case typed('G') && view.OnGroups != nil:
		view.OnGroups(true)
	case typed('A') && view.OnActivity != nil:
		view.OnActivity()
	case typed('P') && view.OnFilesByPackage != nil:
		view.OnFilesByPackage()
	case typed('E') && view.OnExport != nil:
		view.OnExport()
	case typed('m') && view.OnMarkdown != nil:
		view.OnMarkdown()
	}
}

// handleNoteKey opens the note editor when the key that typed c comes up,
// not when it goes down. The character can reach ebitenui a tick after the
// key reads as pressed, so opening sooner let the editor, focused by then,
// catch the "c". By the release it has been delivered, and key repeat has
// stopped. A "c" typed into the editor disarms it, so the editor cannot
// reopen when that key comes up after Enter.
func (view *CodeView) handleNoteKey() {
	if !view.noteKey.update('c', !view.Suspended) || view.Suspended {
		return
	}
	if view.HasSelection() && view.OnNoteSelection != nil {
		view.OnNoteSelection()
		return
	}
	if view.Current() >= 0 && view.OnEditNote != nil {
		view.OnEditNote(view.file, view.Current())
	}
}

// handleAskKey opens the AI question when a comes up, for the reason
// handleNoteKey gives.
func (view *CodeView) handleAskKey() {
	if !view.askKey.update('a', !view.Suspended) || view.Suspended || view.OnAsk == nil {
		return
	}
	if view.Current() < 0 {
		view.Notices.Notify("Put a change in focus (n) to ask about it")
		return
	}
	view.OnAsk(view.file, view.Current(), view.SelectedText())
}

// handlePullListKey lists pull requests when p comes up, for the reason
// handleNoteKey gives: the list's filter takes the keys. It works with no
// file on show, as when grasp pr starts with no pull request.
func (view *CodeView) handlePullListKey() {
	if view.pullListKey.update('p', !view.Suspended) && !view.Suspended && view.OnPullList != nil {
		view.OnPullList()
	}
}

// takePress takes a press beside a change: it checks it, or unchecks it.
func (view *CodeView) takePress(spot code.Spot, _ image.Point) bool {
	if !spot.Beside || spot.Change < 0 {
		return false
	}
	view.code.SetChange(spot.Change)
	view.setChecked(spot.Change, !view.file.Checked[spot.Change])
	return true
}

// ChangeAt is the file on show and the change whose lines or note are at a
// screen point, with ok false when the point is on anything else.
func (view *CodeView) ChangeAt(point image.Point) (*review.File, int, bool) {
	if view.file == nil {
		return nil, 0, false
	}
	spot, ok := view.code.SpotAt(point)
	if change := view.changeOf(spot); ok && change >= 0 {
		return view.file, change, true
	}
	return nil, 0, false
}

// changeOf is the change at a spot: of its line, or of the note there.
func (view *CodeView) changeOf(spot code.Spot) int {
	if kind, index := noteOf(spot.Note); kind == changeNote {
		return index
	}
	return spot.Change
}

// SetSearch searches the file for query, highlights every match and steps
// to the first one at or after the top of the view. An empty query clears
// the search.
func (view *CodeView) SetSearch(query string) {
	view.search, view.match = query, 0
	view.code.Find(query)
	if query == "" {
		return
	}
	view.lastSearch = query
	view.StepMatch(1)
}

// StepMatch steps to the next match (direction 1) or the previous (-1),
// wrapping around the file.
func (view *CodeView) StepMatch(direction int) {
	if view.file != nil {
		view.match = view.code.Next(direction)
	}
}

// FindAgain steps to the next match (direction 1) or the previous (-1). With
// no search highlighted it brings back the last query first, stepping from
// the top of the view; it does nothing if nothing was ever searched.
func (view *CodeView) FindAgain(direction int) {
	if view.search == "" {
		if view.lastSearch == "" || view.file == nil {
			return
		}
		view.search = view.lastSearch
		view.code.Find(view.search)
	}
	view.StepMatch(direction)
}

// SearchActive reports whether a search is highlighted.
func (view *CodeView) SearchActive() bool { return view.search != "" }

// HasSelection reports whether text is selected: some by letter, or more
// lines than the one pressed.
func (view *CodeView) HasSelection() bool {
	if view.file == nil {
		return false
	}
	if _, ok := view.code.Selection(); ok {
		return true
	}
	_, first, last, ok := view.code.PickedOn()
	return ok && first != last
}

// SelectedText is the selected code, "" when nothing is selected.
func (view *CodeView) SelectedText() string {
	if !view.HasSelection() {
		return ""
	}
	return view.code.PickedText()
}

// SelectedLines are the lines the selection touches, as diff line indexes
// first to last, and whether it is on the old side: it keeps to the side it
// began on. A selection that ends at the start of a line leaves that line
// out.
func (view *CodeView) SelectedLines() (int, int, bool, bool) {
	if !view.HasSelection() {
		return 0, 0, false, false
	}
	side, first, last, _ := view.code.PickedOn()
	if selection, ok := view.code.Selection(); ok && selection.End == 0 && last > first {
		last--
	}
	return view.indexOf(side, first), view.indexOf(side, last), side == diff.Old, true
}

// ClearSelection drops the selection.
func (view *CodeView) ClearSelection() { view.code.Unpick() }

// HasMarkedLine says a line pressed is marked in the file on show: shift and
// a press select from it.
func (view *CodeView) HasMarkedLine() bool {
	if view.file == nil || view.HasSelection() {
		return false
	}
	_, _, _, ok := view.code.PickedOn()
	return ok
}

// ClearMarkedLine forgets the line pressed.
func (view *CodeView) ClearMarkedLine() {
	view.code.Unpick()
	view.marked = markedLine{}
}

// copy hands the selection to the host for the clipboard, or with nothing
// selected the change in focus.
func (view *CodeView) copy() {
	if view.OnCopy == nil {
		return
	}
	if text := view.SelectedText(); text != "" {
		view.OnCopy(text, describeLines(text, "selection"))
		return
	}
	if current := view.Current(); current >= 0 {
		change := view.file.Changes[current]
		text := ChangeText(view.file.Diff.Lines, change.First, change.Last)
		view.OnCopy(text, describeLines(text, "change"))
	}
}

// copyChangeMarkdown hands the host the change in focus as Markdown — its
// location, the change as a diff, and its note — to paste to the author.
func (view *CodeView) copyChangeMarkdown() { view.CopyChange(view.Current()) }

// CopyChange copies a change of the file on show as Markdown.
func (view *CodeView) CopyChange(change int) {
	if view.OnCopy == nil || view.file == nil || change < 0 || change >= len(view.file.Changes) {
		return
	}
	description := "change as Markdown"
	if view.file.Notes[change] != "" {
		description = "change and note as Markdown"
	}
	view.OnCopy(export.Change(view.file, change), description)
}

func describeLines(text string, what string) string {
	count := strings.Count(text, "\n") + 1
	if count == 1 {
		return what + " (1 line)"
	}
	return fmt.Sprintf("%s (%d lines)", what, count)
}

// controlPressed reports Control, or Command on a Mac.
func controlPressed() bool {
	return ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
}

// repeating reports a key press, repeating while it is held.
func repeating(key ebiten.Key) bool {
	const delay, interval = 18, 3
	duration := inpututil.KeyPressDuration(key)
	return duration == 1 || (duration >= delay && (duration-delay)%interval == 0)
}

// drawing ----------------------------------------------------------------

// Render is part of ebitenui's widget interface.
func (view *CodeView) Render(screen *ebiten.Image) {
	view.widget.Render(screen)
	rect := view.widget.Rect
	geometry := view.layout()
	if view.file == nil {
		canvas := screen.SubImage(rect).(*ebiten.Image)
		fill(canvas, rect, view.theme.Background)
		view.drawText(canvas, "No changes.", float64(geometry.body.Min.X)+20*view.scale, float64(geometry.body.Min.Y), view.theme.Dim, text.AlignStart)
		return
	}
	view.code.Render(screen)
	view.drawHeader(screen, geometry)
	view.drawFooter(screen, geometry)
	view.drawMenu(screen)
}

func (view *CodeView) drawHeader(screen *ebiten.Image, geometry layout) {
	header := geometry.header
	fill(screen, header, view.theme.HeaderBackground)
	file := view.file.Diff
	top := float64(header.Min.Y) + (float64(header.Dy())-view.lineHeight)/2
	x := float64(header.Min.X) + 12*view.scale

	if view.scope != "" {
		view.drawText(screen, view.scope, x, top, view.theme.Dim, text.AlignStart)
		x += text.Advance(view.scope, view.face) + 2*view.characterWidth
	}
	if view.InSource() {
		tag := "not in the diff"
		if view.SourceTag != "" {
			tag = view.SourceTag
		}
		view.drawText(screen, tag, x, top, view.theme.Fresh, text.AlignStart)
		x += text.Advance(tag, view.face) - 2*view.characterWidth
	} else {
		view.drawText(screen, file.Status.Letter(), x, top, view.theme.Accent, text.AlignStart)
	}
	name := file.Path()
	if file.Status == diff.Renamed {
		name = file.OldPath + "  ->  " + file.NewPath
	}
	view.drawText(screen, name, x+3*view.characterWidth, top, view.theme.Text, text.AlignStart)
	if generated := view.file.Generated; generated != "" {
		label := "generated"
		if generated != "generated" {
			label = "generated by " + generated
		}
		nameEnd := x + 3*view.characterWidth + text.Advance(name, view.face)
		view.drawText(screen, label, nameEnd+2*view.characterWidth, top, view.theme.Dim, text.AlignStart)
	}

	progress := fmt.Sprintf("%d / %d in file", view.file.Reviewed(), len(view.file.Changes))
	if view.InSource() {
		progress = "read only"
	}
	if view.search != "" {
		matches := len(view.code.Matches())
		switch {
		case matches == 0:
			progress = "no matches   " + progress
		case view.match == 0:
			progress = fmt.Sprintf("%d matches   ", matches) + progress
		default:
			progress = fmt.Sprintf("match %d / %d   ", view.match, matches) + progress
		}
	}
	if notes := view.file.NoteCount(); notes > 0 {
		progress = fmt.Sprintf("%d %s   ", notes, map[bool]string{true: "note", false: "notes"}[notes == 1]) + progress
	}
	if fresh := view.file.FreshOpen(); fresh > 0 {
		progress = fmt.Sprintf("%d new   ", fresh) + progress
	}
	if layout := view.layoutLabel(); layout != "" {
		progress = layout + "   " + progress
	}
	colour := view.theme.Dim
	if view.file.Done() {
		colour = view.theme.AddedMarker
	}

	// The whole review's progress sits at the far right, the file's before it.
	reviewed, total := view.review.Progress()
	overall := fmt.Sprintf("%d / %d overall", reviewed, total)
	overallColour := view.theme.Text
	if reviewed == total {
		overallColour = view.theme.AddedMarker
	}
	right := float64(header.Max.X) - 12*view.scale
	view.drawText(screen, overall, right, top, overallColour, text.AlignEnd)
	right -= text.Advance(overall, view.face) + 3*view.characterWidth
	view.drawText(screen, progress, right, top, colour, text.AlignEnd)
	var history []string
	if view.canBack {
		history = append(history, "alt+←")
	}
	if view.canForward {
		history = append(history, "alt+→")
	}
	if len(history) > 0 {
		right -= text.Advance(progress, view.face) + 3*view.characterWidth
		view.drawText(screen, strings.Join(history, "   "), right, top, view.theme.Fresh, text.AlignEnd)
	}
}

// layoutLabel names the layout for the header when the reviewer chose split:
// "split", or why this file shows unified when that is not plain to see.
func (view *CodeView) layoutLabel() string {
	switch {
	case !view.Split() || view.InSource():
		return ""
	case view.code.SplitShown():
		return "split"
	case view.file.Diff.Status == diff.AddedFile, view.file.Diff.Status == diff.DeletedFile, len(view.file.Changes) == 0:
		return ""
	}
	return "too narrow to split"
}

func (view *CodeView) drawFooter(screen *ebiten.Image, geometry layout) {
	footer := geometry.footer
	fill(screen, footer, view.theme.HeaderBackground)
	top := float64(footer.Min.Y) + (float64(footer.Dy())-view.lineHeight)/2
	switch {
	case view.Notices.Problem() != "":
		view.drawText(screen, view.Notices.Problem(), float64(footer.Min.X)+12*view.scale, top, view.theme.Problem, text.AlignStart)
	case view.Notices.Fresh():
		view.drawText(screen, view.Notices.Notice(), float64(footer.Min.X)+12*view.scale, top, view.theme.Notice, text.AlignStart)
	default:
		limit := float64(footer.Max.X) - 12*view.scale
		if view.status != "" {
			limit -= text.Advance(view.status, view.face) + 3*view.characterWidth
		}
		view.drawHelp(screen, float64(footer.Min.X)+12*view.scale, limit, top)
	}
	if view.status != "" {
		view.drawText(screen, view.status, float64(footer.Max.X)-12*view.scale, top, view.theme.Dim, text.AlignEnd)
	}
}

// GroupMark is how a change shows for the group in focus.
type GroupMark struct {
	// Colour is the bar beside a change in the group; nil for none.
	Colour color.Color
	// Outside fades a change that is not in the group.
	Outside bool
	// Moved rings the change's dot place: the reviewer put it in the group
	// by hand.
	Moved bool
}

// HelpKey is a key and what it does, for the help line in the footer.
type HelpKey struct {
	Key   string
	Label string
}

// help is the footer's keys, most useful first: those that don't fit the
// width are left off the end.
var help = []HelpKey{
	{"n N", "change"}, {"u", "unreviewed"}, {"x", "review+next"}, {"space", "toggle+next"}, {"shift shift", "anything"}, {"?", "keys"}, {"shift+space", "file"},
	{"right-click", "menu"}, {"a", "ask AI"}, {"c", "note"},
	{"/", "find"}, {"< >", "commit"}, {"ctrl+click", "definition"}, {"alt+←", "back"},
	{"g G", "groups"}, {"o", "overview"}, {"- +", "zoom"}, {"E", "export"}, {"e", "folds"}, {"s", "split"}, {"[ ]", "file"}, {"ctrl+q", "quit"},
}

// helpExtraAt is where ExtraHelp goes in the help line: after the review
// keys, before the rest.
const helpExtraAt = 9

// drawHelp draws the keys bright and what they do dim, entries a short gap
// apart, as many as fit before limit.
func (view *CodeView) drawHelp(screen *ebiten.Image, x float64, limit float64, top float64) {
	entries := append(append(append([]HelpKey{}, help[:helpExtraAt]...), view.ExtraHelp...), help[helpExtraAt:]...)
	gap := 2 * view.characterWidth
	for _, entry := range entries {
		keyWidth := text.Advance(entry.Key, view.face)
		width := keyWidth + view.characterWidth + text.Advance(entry.Label, view.face)
		if x+width > limit {
			return
		}
		view.drawText(screen, entry.Key, x, top, view.theme.Text, text.AlignStart)
		view.drawText(screen, entry.Label, x+keyWidth+view.characterWidth, top, view.theme.Dim, text.AlignStart)
		x += width + gap
	}
}

func (view *CodeView) drawText(destination *ebiten.Image, value string, x float64, top float64, colour color.Color, align text.Align) {
	options := &view.drawOptions
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(x), math.Round(top+view.textOffset))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	options.PrimaryAlign = align
	text.Draw(destination, value, view.face, options)
}

func fill(destination *ebiten.Image, rect image.Rectangle, colour color.Color) {
	vector.FillRect(destination, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}

func fillFloat(destination *ebiten.Image, x float64, y float64, width float64, height float64, colour color.Color) {
	vector.FillRect(destination, float32(x), float32(y), float32(width), float32(height), colour, false)
}

// mouseTint is the line under the mouse: a wash of the text's colour,
// which shows on light and dark themes alike, over any line's background.
func mouseTint(colour color.Color) color.Color {
	value := color.NRGBAModel.Convert(colour).(color.NRGBA)
	value.A = 0x14
	return value
}

// tokenTint is the token under the mouse: the mouse's line tint again,
// so it reads as a shade darker of the same.
func tokenTint(colour color.Color) color.Color {
	value := color.NRGBAModel.Convert(colour).(color.NRGBA)
	value.A = 0x1c
	return value
}
