package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/syntax/units"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/codegrasp/ask"
	"github.com/wolfgarnet/codegrasp/browse"
	"github.com/wolfgarnet/codegrasp/requests"
	"github.com/wolfgarnet/codegrasp/review"
)

// requestsPane is the change requests in the left pane, in place of the
// tree: by status, each with its targets under it.
type requestsPane struct {
	list  *widget.List
	found []requests.Request
}

// requestRow is a line of the requests list: a status's heading, a
// request, or one of its targets, where it is now.
type requestRow struct {
	status  string
	count   int
	request *requests.Request
	// target indexes the request's targets; -1 is the request itself.
	target int
	line   int
	state  requests.State
}

// requestPanel shows a change request under the code, with what an agent
// carrying it out says.
type requestPanel struct {
	panel   *widgets.FixedHeight
	title   *widget.Text
	area    *widget.TextArea
	open    bool
	request requests.Request

	running bool
	output  strings.Builder
	failed  string
	events  <-chan ask.Event
	cancel  context.CancelFunc
}

// requestKey is R while browsing: a request on the selection, or the
// requests listed.
func (app *app) requestKey() {
	view := app.view
	if view.InSource() && view.HasSelection() {
		if first, last, _, ok := view.SelectedLines(); ok {
			app.requestOn(view.File(), first, last, "the selection")
			return
		}
	}
	app.toggleRequests()
}

// newRequest is a request on lines of a file, diff line indexes first to
// last, with what helps an agent: the callers, when known, and the notes
// on the lines.
func (app *app) newRequest(file *review.File, first int, last int, symbol string) requests.Request {
	var texts []string
	for _, line := range file.Diff.Lines {
		texts = append(texts, line.Text)
	}
	target := requests.NewTarget(file.Diff.Path(), texts, first, last, symbol)
	target.First, target.Last = file.Diff.Lines[first].New, file.Diff.Lines[last].New
	request := requests.Request{
		Status: requests.Open, Written: time.Now(), Repository: filepath.Base(app.requestTop),
		Author: browse.UserName(app.requestTop), Targets: []requests.Target{target},
	}
	revision := ""
	if app.browser != nil {
		revision = app.browser.revision
	}
	if short, err := browse.ShortHash(app.requestTop, revision); err == nil {
		request.Revision = short
	}
	var context []string
	if calls := app.callsFor(file.Diff.Path(), symbol); calls != nil && app.navigator.calls != nil {
		if callers, _ := calls(); callers != "" {
			context = append(context, "Callers:\n"+indentLines(callers))
		}
	}
	if notes := rangeNotesBetween(file, first, last); notes != "" {
		context = append(context, "Notes on the target:\n"+indentLines(notes))
	}
	request.Context = strings.Join(context, "\n")
	return request
}

// indentLines makes text a Markdown list, one item a line.
func indentLines(text string) string {
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		lines = append(lines, "- "+line)
	}
	return strings.Join(lines, "\n")
}

// lineSymbol is the Go declaration a line is in, "" for none.
func lineSymbol(file *review.File, index int) string {
	if path.Ext(file.Diff.NewPath) != ".go" {
		return ""
	}
	newSide := file.Diff.Text(diff.New)
	name, _ := units.GoSymbol(newSide.Source, file.Diff.Lines[index].New-1)
	return name
}

// requestOn opens the editor for a request on lines of a file, diff line
// indexes first to last, named name.
func (app *app) requestOn(file *review.File, first int, last int, name string) {
	request := app.newRequest(file, first, last, lineSymbol(file, first))
	app.openRequestEditor(file, request, "", name)
}

// openRequestEditor opens the note editor on a request, with draft in it.
func (app *app) openRequestEditor(file *review.File, request requests.Request, draft string, name string) {
	editor := app.editor
	if !editor.isOpen() && !editor.removePending {
		app.right.AddChild(editor.row)
	}
	editor.removePending = false
	editor.file, editor.change, editor.rangeNote, editor.oldNote = file, -1, nil, nil
	editor.request = &request
	editor.use(editor.requestInput)
	editor.label.Label = "Change request on " + name
	editor.input.SetText(draft)
	editor.focusPending = true
	app.view.Suspended = true
}

// saveRequest saves a request as the reader wrote it.
func (app *app) saveRequest(request requests.Request, text string) {
	if strings.TrimSpace(text) == "" {
		app.notices.Notify("No change request written")
		return
	}
	if err := requests.Draft(&request, text); err != nil {
		app.notices.SetProblem("Not saved: " + err.Error())
		return
	}
	if err := requests.Save(app.requestsDirectory, &request); err != nil {
		app.notices.SetProblem("Not saved: " + err.Error())
		return
	}
	app.notices.Notify("Saved the change request " + app.requestName(request) + " · R lists them")
	if app.requestsOpen() {
		app.listRequests()
	}
}

// requestName is where a request is kept, from the repository's top when
// it is in it.
func (app *app) requestName(request requests.Request) string {
	if relative, err := filepath.Rel(app.requestTop, request.File); err == nil && filepath.IsLocal(relative) {
		return filepath.ToSlash(relative)
	}
	return filepath.Base(request.File)
}

// draftRequest asks the agent to draft a request from the conversation,
// to edit before it is saved.
func (app *app) draftRequest() {
	panel := app.asker
	target := panel.target
	if target.lines == nil || target.file == nil {
		app.notices.Notify("Change requests are on code read: ask about a function or a selection while browsing")
		return
	}
	if panel.running {
		app.notices.Notify("Still answering — Escape stops it")
		return
	}
	panel.drafting = true
	app.submitQuestion(requests.DraftQuestion)
}

// requestFromDraft opens the editor on a request the agent drafted, about
// the conversation's code, with the answer it came from.
func (app *app) requestFromDraft(draft string) {
	panel := app.asker
	target := panel.target
	request := app.newRequest(target.file, target.lines.first, target.lines.last, target.symbol)
	if len(panel.turns) >= 2 {
		answer := panel.turns[len(panel.turns)-2].Answer
		request.Context = strings.TrimSpace(request.Context + "\n\nThe answer it came from:\n\n" + answer)
	}
	name := target.symbol
	if name == "" {
		name = target.about
	}
	app.openRequestEditor(target.file, request, strings.Trim(strings.TrimSpace(draft), "`"), name)
}

// toggleRequests shows the requests in the left pane, or the tree back.
func (app *app) toggleRequests() {
	browser := app.browser
	if browser.requests != nil {
		app.closeRequests()
		return
	}
	browser.history, browser.outline, browser.marks = nil, nil, nil
	browser.requests = &requestsPane{}
	browser.requests.list = app.leftKit().List(0,
		func(entry any) string { return app.requestLabel(entry.(*requestRow)) },
		func(entry any) { app.pickRequest(entry.(*requestRow)) },
		widget.ListOpts.AllowReselect(),
		widget.ListOpts.EntryProcessBBCode(true),
	)
	app.listRequests()
	app.placeBrowsePane()
}

// requestsOpen says the requests are on show, for Escape.
func (app *app) requestsOpen() bool {
	return app.browsing() && app.browser.requests != nil
}

// closeRequests puts the tree back.
func (app *app) closeRequests() {
	app.browser.requests = nil
	app.placeBrowsePane()
}

// listRequests reads the requests again and lists them.
func (app *app) listRequests() {
	pane := app.browser.requests
	found, problems := requests.List(app.requestsDirectory)
	if len(problems) > 0 {
		app.notices.SetProblem(problems[0].Error())
	}
	pane.found = found
	var entries []any
	for _, row := range app.requestRows(pane.found) {
		entries = append(entries, row)
	}
	pane.list.SetEntries(entries)
}

// requestRows are the requests by status, open first, each followed by
// its targets, where they are now.
func (app *app) requestRows(found []requests.Request) []*requestRow {
	var rows []*requestRow
	for _, status := range requests.Statuses {
		var under []*requestRow
		for index := range found {
			request := &found[index]
			if request.Status != status && !(status == requests.Open && !knownStatus(request.Status)) {
				continue
			}
			under = append(under, &requestRow{request: request, target: -1})
			for target := range request.Targets {
				line, state := app.locateTarget(request.Targets[target])
				under = append(under, &requestRow{request: request, target: target, line: line, state: state})
			}
		}
		if len(under) == 0 {
			continue
		}
		count := 0
		for _, row := range under {
			if row.target < 0 {
				count++
			}
		}
		rows = append(rows, &requestRow{status: status, count: count, target: -1})
		rows = append(rows, under...)
	}
	return rows
}

// knownStatus says a status is one listed; others are listed as open.
func knownStatus(status string) bool {
	for _, known := range requests.Statuses {
		if status == known {
			return true
		}
	}
	return false
}

// locateTarget is where a target's code is now in the working tree.
func (app *app) locateTarget(target requests.Target) (int, requests.State) {
	file, err := app.browseSource(target.Path)
	if err != nil {
		return target.First, requests.Changed
	}
	var lines []string
	for _, line := range file.Diff.Lines {
		lines = append(lines, line.Text)
	}
	return requests.Locate(target, lines)
}

// requestLabel is a line of the requests list.
func (app *app) requestLabel(row *requestRow) string {
	switch {
	case row.request == nil:
		return app.listMark(markdown.Text(strings.ToUpper(row.status[:1])+row.status[1:], "")) + fmt.Sprintf(" (%d)", row.count)
	case row.target < 0:
		return "  " + markdown.Text(row.request.Title, "") + app.listMark(" · "+row.request.Written.Format("2006-01-02"))
	}
	target := row.request.Targets[row.target]
	where := fmt.Sprintf("%s:%d", target.Path, row.line)
	if target.Symbol != "" {
		where += " " + target.Symbol
	}
	label := "      " + markdown.Text(where, "")
	switch row.state {
	case requests.Moved:
		label += app.listMark(" (moved)")
	case requests.Changed:
		label += " " + markdown.Text("(changed)", hexColour(app.theme.Accent))
	}
	return label
}

// pickRequest shows a request, or goes to a target's code.
func (app *app) pickRequest(row *requestRow) {
	switch {
	case row.request == nil:
	case row.target < 0:
		app.showRequest(*row.request)
	default:
		app.browseFile(row.request.Targets[row.target].Path, row.line, true)
	}
}

func (app *app) newRequestPanel() {
	theme, scale := app.theme, app.scale
	panel := &requestPanel{}
	app.requester = panel
	panel.title = widget.NewText(
		widget.TextOpts.Text("", app.belowFace(), theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)
	background := image.NewNineSliceColor(theme.Background)
	panel.area = widget.NewTextArea(
		widget.TextAreaOpts.ContainerOpts(widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(0, int(60*scale)))),
		widget.TextAreaOpts.ScrollContainerImage(&widget.ScrollContainerImage{Idle: background, Disabled: background, Mask: background}),
		widget.TextAreaOpts.SliderParams(app.belowKit().SliderParams()),
		widget.TextAreaOpts.ShowVerticalScrollbar(),
		widget.TextAreaOpts.FontFace(app.belowFace()),
		widget.TextAreaOpts.FontColor(theme.Text),
		widget.TextAreaOpts.TextPadding(widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		widget.TextAreaOpts.ProcessBBCode(true),
	)
	buttons := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(int(8*scale)),
		widget.RowLayoutOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)))
	buttons.AddChild(
		app.newButton(app.belowFace(), "Copy", "Copy the request, as its file reads, for any agent.", app.copyRequest),
		app.newButton(app.belowFace(), "Send to agent", "Run requests.command on the request: an agent that edits the files.", app.sendRequest),
		app.newButton(app.belowFace(), "Done", "Mark the request done.", func() { app.setRequestStatus(requests.Done) }),
		app.newButton(app.belowFace(), "Drop", "Mark the request dropped.", func() { app.setRequestStatus(requests.Dropped) }),
		app.newButton(app.belowFace(), "Reopen", "Mark the request open again.", func() { app.setRequestStatus(requests.Open) }),
	)
	container := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true, false}),
		)),
	)
	container.AddChild(panel.title, panel.area, buttons)
	panel.panel = widgets.NewResizable(container, int(320*scale), scale, &app.theme.Theme)
}

// showRequest shows a request in the panel under the code.
func (app *app) showRequest(request requests.Request) {
	if app.requester == nil {
		app.newRequestPanel()
	}
	panel := app.requester
	if panel.running && panel.request.File != request.File {
		app.notices.Notify("An agent is carrying out another request — Escape stops it")
		return
	}
	if panel.request.File != request.File {
		panel.output.Reset()
		panel.failed = ""
	}
	panel.request = request
	if !panel.open {
		app.below.AddChild(panel.panel)
		panel.open = true
	}
	app.renderRequest()
}

// renderRequest draws the request, as its file reads, and what the agent
// said.
func (app *app) renderRequest() {
	panel := app.requester
	status := panel.request.Status
	if panel.running {
		status += " · the agent is working"
	}
	panel.title.Label = fmt.Sprintf("Change request · %s · %s", status, app.requestName(panel.request))
	text := markdown.Render(app.requestText(panel.request), app.markdownStyle())
	if output := strings.TrimSpace(panel.output.String()); output != "" {
		text += "\n\n" + markdown.Text("The agent:", app.markdownStyle().Strong) + "\n\n" + markdown.Render(output, app.markdownStyle())
	}
	if panel.failed != "" {
		text += "\n\n" + markdown.Text("The agent failed: "+panel.failed, app.markdownStyle().Dim)
	}
	panel.area.SetText(text)
}

// requestText is the request as its file reads now, edits by hand
// included.
func (app *app) requestText(request requests.Request) string {
	if data, err := os.ReadFile(request.File); err == nil {
		return string(data)
	}
	return requests.Markdown(request)
}

// requestPanelOpen says the panel is on show, for Escape.
func (app *app) requestPanelOpen() bool {
	return app.requester != nil && app.requester.open
}

// requestRunning says an agent is carrying a request out, for Escape.
func (app *app) requestRunning() bool {
	return app.requester != nil && app.requester.running
}

func (app *app) closeRequestPanel() {
	panel := app.requester
	app.stopRequest()
	app.below.RemoveChild(panel.panel)
	panel.open = false
}

func (app *app) copyRequest() {
	app.copyToClipboard(app.requestText(app.requester.request), "the change request")
}

// setRequestStatus marks the request on show open, done or dropped.
func (app *app) setRequestStatus(status string) {
	panel := app.requester
	if err := requests.SetStatus(panel.request.File, status); err != nil {
		app.notices.SetProblem(err.Error())
		return
	}
	panel.request.Status = status
	app.renderRequest()
	if app.requestsOpen() {
		app.listRequests()
	}
}

// sendRequest runs the reader's own agent on the request, in the
// repository's top folder: it edits the files, which grasp's agents
// never do, so it runs only when the reader has set requests.command.
func (app *app) sendRequest() {
	panel := app.requester
	if len(app.requestCommand) == 0 {
		app.notices.Notify("Set requests.command in your settings to send requests to an agent that edits files; Copy copies one for any agent")
		return
	}
	if panel.running {
		app.notices.Notify("The agent is still working — Escape stops it")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	panel.cancel, panel.running, panel.failed = cancel, true, ""
	panel.output.Reset()
	prompt := requests.AgentPrompt(app.requestText(panel.request))
	panel.events = ask.Run(ctx, ask.Custom(app.requestCommand), app.requestTop, "", prompt)
	app.renderRequest()
}

// pollRequest takes the agent's events, on the UI's goroutine.
func (app *app) pollRequest() {
	panel := app.requester
	if panel == nil || !panel.running {
		return
	}
	changed := false
	defer func() {
		if changed {
			app.renderRequest()
		}
	}()
	for {
		select {
		case event, more := <-panel.events:
			if !more {
				panel.running, panel.cancel, panel.events, changed = false, nil, nil, true
				if panel.failed == "" {
					app.notices.Notify("The agent is done: its edits are in the working tree, to review")
				}
				return
			}
			if event.Text != "" {
				panel.output.WriteString(event.Text)
				changed = true
			}
			if event.Answer != "" && panel.output.Len() == 0 {
				panel.output.WriteString(event.Answer)
				changed = true
			}
			if event.Error != "" {
				panel.failed, changed = event.Error, true
			}
		default:
			return
		}
	}
}

// stopRequest stops the agent carrying a request out.
func (app *app) stopRequest() {
	panel := app.requester
	if panel == nil || !panel.running {
		return
	}
	panel.cancel()
	panel.failed = "stopped"
	panel.running = false
	app.renderRequest()
}
