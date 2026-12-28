package main

import (
	"context"
	"fmt"
	stdimage "image"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/markdown/document"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/codegrasp/ask"
	"github.com/wolfgarnet/codegrasp/export"
	"github.com/wolfgarnet/codegrasp/review"
)

// askPanel is the AI conversation about one target: a panel under the code
// showing the questions and streamed answers, and a question row below it.
type askPanel struct {
	agent    ask.Agent
	agentErr error

	panel *widgets.FixedHeight
	title *widget.Text
	// document shows the conversation.
	document *document.Document
	row      *widget.Container
	input    *widget.TextInput
	open     bool
	// focusPending focuses the question input on the next update.
	focusPending bool

	// The conversation: what it is about, with what goes with the first
	// question, the agent's session for following up, and the turns.
	target  askTarget
	session string
	turns   []ask.Turn

	// transcript is the conversation as shown, in parts, rendered as
	// Markdown into area when dirty.
	transcript []askPart
	dirty      bool

	// The question being answered, when running.
	running  bool
	question string
	answer   strings.Builder
	final    string // the whole answer, from agents that report it at the end
	events   <-chan ask.Event
	// gathered delivers the history read before the first question, for
	// the follow-ups' context.
	gathered chan string
	// drafting says the question under way drafts a change request, which
	// opens in the editor when answered.
	drafting bool
	cancel   context.CancelFunc
	started  time.Time
	activity string
	failed   string
}

// askPart is one part of the conversation on show.
type askPart struct {
	kind askPartKind
	text string
}

type askPartKind int

const (
	questionPart askPartKind = iota
	answerPart
	// noticePart is a word from grasp: stopped, failed.
	noticePart
)

// askWrite adds text to the conversation on show: to the last part when it
// is an answer still arriving, else as a new part.
func (app *app) askWrite(kind askPartKind, text string) {
	panel := app.asker
	if last := len(panel.transcript) - 1; kind == answerPart && last >= 0 && panel.transcript[last].kind == answerPart {
		panel.transcript[last].text += text
	} else {
		panel.transcript = append(panel.transcript, askPart{kind: kind, text: text})
	}
	panel.dirty = true
}

// renderAsk shows the conversation again when it changed, as one
// Markdown text: questions strong, notices quoted, answers as written.
// Once per poll at most, so a streamed answer isn't rendered for every
// piece. Scrolled to its end, it stays there as the answer arrives.
func (app *app) renderAsk() {
	panel := app.asker
	if !panel.dirty {
		return
	}
	panel.dirty = false
	shown := panel.document
	before := shown.Offset()
	shown.ScrollBy(1 << 30)
	atEnd := shown.Offset() == before
	shown.ScrollBy(before - shown.Offset())
	shown.SetText(transcriptMarkdown(panel.transcript))
	if atEnd {
		shown.ScrollBy(1 << 30)
	}
}

// transcriptMarkdown is a conversation as Markdown.
func transcriptMarkdown(transcript []askPart) string {
	var parts []string
	for _, part := range transcript {
		switch part.kind {
		case questionPart:
			parts = append(parts, "**› "+escapeMarkdown(part.text)+"**")
		case noticePart:
			var lines []string
			for _, line := range strings.Split(part.text, "\n") {
				lines = append(lines, "> "+escapeMarkdown(line))
			}
			parts = append(parts, strings.Join(lines, "\n"))
		default:
			parts = append(parts, part.text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// escapeMarkdown keeps text written by the user from being read as
// Markdown.
func escapeMarkdown(text string) string {
	var escaped strings.Builder
	for _, character := range text {
		if strings.ContainsRune("\\`*_{}[]()#+-.!|~<>", character) {
			escaped.WriteRune('\\')
		}
		escaped.WriteRune(character)
	}
	return escaped.String()
}

// docsNotice says which documents a question names for the agent to read
// first, each with why.
func docsNotice(docs []ask.Doc) string {
	lines := []string{"Documents named for the agent to read first:"}
	for _, doc := range docs {
		lines = append(lines, "  "+doc.Path+" ("+doc.Why+")")
	}
	return strings.Join(lines, "\n")
}

// clearAsk empties the conversation on show.
func (app *app) clearAsk() {
	app.asker.transcript = nil
	app.asker.dirty = true
	app.renderAsk()
}

func (app *app) newAskPanel(face *text.Face, agent ask.Agent, agentErr error) {
	theme := app.theme
	scale := app.scale
	panel := &askPanel{agent: agent, agentErr: agentErr}
	app.asker = panel

	panel.title = widget.NewText(
		widget.TextOpts.Text("", face, theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)
	background := image.NewNineSliceColor(theme.Background)
	// Answers are Markdown: their flowcharts drawn, their links to the
	// repository's files followed.
	panel.document = document.New(app.belowKit())
	panel.document.OnLink = func(target string) { app.openLink("", target) }
	panel.document.Style = app.markdownStyle
	buttons := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(int(8*scale)),
		widget.RowLayoutOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)))
	buttons.AddChild(
		app.newButton(face, "Save answer as note", "Keep the answer as a note on the change it is about.", app.saveAnswerAsNote),
		app.newButton(face, "Copy answer", "Copy the answer to the clipboard.", app.copyAnswer),
		app.newButton(face, "Ask again", "Ask the first question anew, about the code as it is now.", app.askAgain),
		app.newButton(face, "Draft change request", "Have the agent draft a change request from the conversation, to edit and save.", app.draftRequest),
	)
	container := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true, false}),
		)),
	)
	container.AddChild(panel.title, panel.document, buttons)
	panel.panel = widgets.NewResizable(container, int(320*scale), scale, &app.theme.Theme)

	panel.row = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
			widget.GridLayoutOpts.Spacing(int(10*scale), 0),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(int(8*scale))),
		)),
	)
	label := widget.NewText(
		widget.TextOpts.Text("Ask "+agent.Name, face, theme.Dim),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	)
	panel.input = widget.NewTextInput(
		widget.TextInputOpts.Face(face),
		widget.TextInputOpts.Color(&widget.TextInputColor{
			Idle: theme.Text, Disabled: theme.Dim, Caret: theme.Text, DisabledCaret: theme.Dim,
		}),
		widget.TextInputOpts.Image(&widget.TextInputImage{Idle: background, Disabled: background}),
		widget.TextInputOpts.Padding(widget.NewInsetsSimple(int(6*scale))),
		widget.TextInputOpts.Placeholder("Your question about this change — Enter asks, Escape stops or closes"),
		widget.TextInputOpts.SubmitOnEnter(true),
		widget.TextInputOpts.IgnoreEmptySubmit(true),
		widget.TextInputOpts.SubmitHandler(func(args *widget.TextInputChangedEventArgs) {
			app.submitQuestion(args.InputText)
		}),
	)
	panel.row.AddChild(label, panel.input)
}

// askTarget is what a conversation is about: a change, or a unit of code.
type askTarget struct {
	// key tells targets apart: the same key continues a conversation.
	key string
	// about names the target in the panel's title.
	about   string
	context ask.Context
	// file and change are where Save answer as note saves; change is -1
	// for a target that is not a change.
	file   *review.File
	change int
	// plain asks about the code alone: no documents are named for it.
	plain bool
	// symbol and hash name the code read and its text when asked; lines
	// are where an answer about it is saved as a note; keep, when set,
	// keeps its first answer.
	symbol string
	hash   string
	lines  *lineRange
	keep   *keptAnswer
	// calls writes out what calls the code and what it calls, once the
	// call graph is built; gather reads its history, in the background,
	// before the first question goes. Either may be nil.
	calls  func() (string, string)
	gather func() string
}

// changeTarget is a change as a target.
func (app *app) changeTarget(file *review.File, change int, selection string) askTarget {
	context := ask.ChangeContext(file, change, app.title, selection)
	context.Pull, context.Commits = app.pullBackground(), app.commitMessages()
	context.Threads = app.threadsBetween(file, file.Changes[change].First, file.Changes[change].Last)
	context.Notes = rangeNotesBetween(file, file.Changes[change].First, file.Changes[change].Last)
	return askTarget{
		key:     "change:" + file.Diff.Path() + ":" + file.Changes[change].ID,
		about:   export.Location(file.Diff, file.Changes[change]),
		context: context,
		file:    file,
		change:  change,
	}
}

// startAsk opens the conversation about a change.
func (app *app) startAsk(file *review.File, change int, selection string) {
	app.startAskAbout(app.changeTarget(file, change, selection))
}

// startAskAbout opens the conversation about a target: the same one again
// when it is already about it, so a follow-up continues it; else a fresh
// one, stopping any answer under way.
func (app *app) startAskAbout(target askTarget) {
	panel := app.asker
	if panel.agentErr != nil {
		app.notices.Notify(panel.agentErr.Error())
		return
	}
	if panel.target.key != target.key || len(panel.turns) == 0 && !panel.running {
		app.resetAsk()
		if !target.plain && target.context.Docs == nil {
			subject := ""
			if target.file != nil {
				subject = target.file.Diff.Path()
			}
			target.context.Docs = app.relevantDocs(subject)
		}
		panel.target = target
		app.clearAsk()
	}
	if !panel.open {
		app.below.AddChild(panel.panel, panel.row)
		panel.open = true
	}
	panel.focusPending = true
	app.refreshAskTitle()
}

// submitQuestion sends a question: the first with the change's context, a
// follow-up by the agent's session, or with the whole conversation again for
// an agent that keeps none.
func (app *app) submitQuestion(question string) {
	panel := app.asker
	question = strings.TrimSpace(question)
	if question == "" || panel.target.key == "" {
		return
	}
	if panel.running {
		app.notices.Notify("Still answering — Escape stops it")
		return
	}
	var prompt string
	switch {
	case len(panel.turns) == 0:
		prompt = ask.FirstPrompt(panel.target.context, question)
	case panel.session != "":
		prompt = ask.FollowUpPrompt(question)
	default:
		prompt = ask.TranscriptPrompt(panel.target.context, panel.turns, question)
	}
	panel.input.SetText("")
	app.askWrite(questionPart, question)
	if len(panel.turns) == 0 && len(panel.target.context.Docs) > 0 {
		app.askWrite(noticePart, docsNotice(panel.target.context.Docs))
	}
	app.renderAsk()

	ctx, cancel := context.WithCancel(context.Background())
	panel.cancel, panel.running = cancel, true
	panel.question, panel.final, panel.activity, panel.failed = question, "", "thinking", ""
	panel.answer.Reset()
	panel.started = time.Now()
	if gather := panel.target.gather; len(panel.turns) == 0 && gather != nil {
		panel.activity = "reading the history"
		panel.gathered = make(chan string, 1)
		panel.events = app.gatherThenRun(ctx, gather, panel.target.context, question, panel.gathered)
		return
	}
	panel.events = app.runAgent(ctx, panel.session, prompt)
}

// gatherThenRun reads what the first question needs that takes a while,
// the history, then asks: in the background. The history also goes to
// gathered, for the follow-ups.
func (app *app) gatherThenRun(ctx context.Context, gather func() string, context ask.Context, question string, gathered chan<- string) <-chan ask.Event {
	events := make(chan ask.Event, 1)
	go func() {
		defer close(events)
		context.History = gather()
		gathered <- context.History
		if ctx.Err() != nil {
			return
		}
		for event := range app.runAgent(ctx, "", ask.FirstPrompt(context, question)) {
			select {
			case events <- event:
			case <-ctx.Done():
			}
		}
	}()
	return events
}

// runAgent asks the agent where the code under review is: the repository's
// top folder, or a pull request's worktree. The worktree is made ready
// first, and held at the pull request's head while the agent reads it, so
// the agent never reads another commit, or one half checked out. That may
// take a checkout, so it happens with the agent, in the background.
func (app *app) runAgent(ctx context.Context, session string, prompt string) <-chan ask.Event {
	agent := app.asker.agent
	navigator := app.navigator
	if navigator == nil || navigator.root == "" {
		return ask.Run(ctx, agent, app.loader.Directory, session, prompt)
	}
	directory, hold := navigator.root, navigator.hold
	if hold == nil {
		return ask.Run(ctx, agent, directory, session, prompt)
	}
	events := make(chan ask.Event, 1)
	go func() {
		defer close(events)
		release, err := hold()
		if err != nil {
			select {
			case events <- ask.Event{Error: err.Error()}:
			case <-ctx.Done():
			}
			return
		}
		defer release()
		for event := range ask.Run(ctx, agent, directory, session, prompt) {
			select {
			case events <- event:
			case <-ctx.Done():
			}
		}
	}()
	return events
}

// pollAsk takes the agent's events, on the UI's goroutine, every tick.
func (app *app) pollAsk() {
	panel := app.asker
	if !panel.running {
		return
	}
	defer app.renderAsk()
	select {
	case history := <-panel.gathered:
		panel.target.context.History = history
		panel.gathered = nil
		panel.activity = "thinking"
	default:
	}
	for {
		select {
		case event, more := <-panel.events:
			if !more {
				app.finishAnswer()
				return
			}
			app.takeEvent(event)
		default:
			app.refreshAskTitle()
			return
		}
	}
}

func (app *app) takeEvent(event ask.Event) {
	panel := app.asker
	if event.Session != "" {
		panel.session = event.Session
	}
	if event.Activity != "" {
		panel.activity = event.Activity
	}
	if event.Text != "" {
		panel.answer.WriteString(event.Text)
		app.askWrite(answerPart, event.Text)
		panel.activity = "writing"
	}
	if event.Answer != "" {
		panel.final = event.Answer
	}
	if event.Error != "" {
		panel.failed = event.Error
		app.askWrite(noticePart, panel.agent.Name+" failed: "+event.Error)
	}
}

// finishAnswer ends a turn when the agent is done.
func (app *app) finishAnswer() {
	panel := app.asker
	answer := panel.answer.String()
	if answer == "" && panel.final != "" {
		answer = panel.final
		app.askWrite(answerPart, answer)
	}
	if answer != "" {
		panel.turns = append(panel.turns, ask.Turn{Question: panel.question, Answer: strings.TrimSpace(answer)})
		if panel.failed == "" {
			app.keepAnswer(strings.TrimSpace(answer))
		}
	}
	if drafting := panel.drafting; drafting {
		panel.drafting = false
		if answer != "" && panel.failed == "" {
			app.requestFromDraft(answer)
		}
	}
	panel.running, panel.cancel, panel.events = false, nil, nil
	app.refreshAskTitle()
}

// stopAsk stops an answer under way, keeping what arrived.
func (app *app) stopAsk() {
	panel := app.asker
	if !panel.running {
		return
	}
	panel.cancel()
	panel.drafting = false // half a draft is no request
	app.askWrite(noticePart, "stopped")
	app.finishAnswer()
	app.renderAsk()
}

// stopWait is how long stopAgents waits for the agents to go.
const stopWait = 2 * time.Second

// stopAgents stops every agent still running, as grasp exits: each runs
// in a process group of its own, so it would outlive grasp, still
// working, and still spending. It waits until each is killed, at most
// stopWait in all; an agent's events close once it is.
func (app *app) stopAgents() {
	var running []<-chan ask.Event
	if panel := app.asker; panel != nil && panel.running {
		panel.cancel()
		running = append(running, panel.events)
	}
	if requester := app.requester; requester != nil && requester.running {
		requester.cancel()
		running = append(running, requester.events)
	}
	if grouper := app.grouper; grouper != nil && grouper.running && grouper.cancel != nil {
		grouper.cancel()
		running = append(running, grouper.events)
	}
	deadline := time.After(stopWait)
	for _, events := range running {
		for open := true; open; {
			select {
			case _, open = <-events:
			case <-deadline:
				return
			}
		}
	}
}

// closeAsk closes the panel, stopping the agent; the conversation is kept,
// so asking about the same change again continues it.
func (app *app) closeAsk() {
	panel := app.asker
	app.stopAsk()
	panel.input.Focus(false)
	app.below.RemoveChild(panel.panel)
	app.below.RemoveChild(panel.row)
	panel.open = false
}

// resetAsk ends the conversation, as when the review is replaced and the
// change it was about may be gone.
func (app *app) resetAsk() {
	panel := app.asker
	if panel == nil {
		return
	}
	app.stopAsk()
	panel.target, panel.session, panel.turns, panel.drafting = askTarget{}, "", nil, false
	app.clearAsk()
}

func (app *app) refreshAskTitle() {
	panel := app.asker
	if panel.target.key == "" {
		return
	}
	about := panel.target.about
	status := fmt.Sprintf("%d %s", len(panel.turns), map[bool]string{true: "answer", false: "answers"}[len(panel.turns) == 1])
	if panel.running {
		status = fmt.Sprintf("%s… %ds", panel.activity, int(time.Since(panel.started).Seconds()))
	}
	panel.title.Label = fmt.Sprintf("%s about %s · %s", panel.agent.Name, about, status)
}

// lastAnswer is the latest answer, or what has arrived of one under way.
func (app *app) lastAnswer() string {
	panel := app.asker
	if panel.running {
		return strings.TrimSpace(panel.answer.String())
	}
	if len(panel.turns) == 0 {
		return ""
	}
	return panel.turns[len(panel.turns)-1].Answer
}

// saveAnswerAsNote puts the latest answer in the change's note, after what
// the note already says.
func (app *app) saveAnswerAsNote() {
	panel := app.asker
	answer := app.lastAnswer()
	if answer == "" || panel.target.key == "" {
		app.notices.Notify("No answer to save yet")
		return
	}
	file, change := panel.target.file, panel.target.change
	if change < 0 && panel.target.lines != nil && file != nil {
		app.saveAnswerOnLines(file, *panel.target.lines, answer)
		return
	}
	if change < 0 {
		app.notices.Notify("Notes belong to changes; this answer is about " + panel.target.about + ". Copy answer copies it")
		return
	}
	note := answer
	if existing := file.Notes[change]; existing != "" {
		note = existing + "\n\n" + answer
	}
	if err := app.view.Review().SetNote(file, change, note); err != nil {
		app.notices.SetProblem("Not saved: " + err.Error())
		return
	}
	app.view.Refresh()
	app.notices.Notify("Saved the answer in the change's note")
}

func (app *app) copyAnswer() {
	answer := app.lastAnswer()
	if answer == "" {
		app.notices.Notify("No answer to copy yet")
		return
	}
	app.copyToClipboard(answer, "the answer")
}

// updateAsk runs before the UI each tick: it focuses a freshly opened
// question, and takes the focus away on a click outside the question row,
// so the view gets its keys back with the conversation still on show.
func (app *app) updateAsk() {
	panel := app.asker
	if !panel.open {
		return
	}
	if panel.focusPending {
		panel.input.Focus(true)
		panel.focusPending = false
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		cursor := stdimage.Pt(ebiten.CursorPosition())
		if !cursor.In(panel.row.GetWidget().Rect) {
			panel.input.Focus(false)
		}
	}
}

// askHasKeys reports whether typing goes to the question input.
func (app *app) askHasKeys() bool {
	panel := app.asker
	return panel.open && (panel.focusPending || panel.input.IsFocused())
}

// newButton makes a button in the tool's style, with a tooltip saying what
// it does.
func (app *app) newButton(face *text.Face, label string, tooltip string, clicked func()) *widget.Button {
	theme := app.theme
	return widget.NewButton(
		widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.ToolTip(app.kit.Tooltip(tooltip))),
		widget.ButtonOpts.Image(app.kit.ToggleImage(false)),
		widget.ButtonOpts.Text(label, face, &widget.ButtonTextColor{Idle: theme.Text, Hover: theme.Text, Pressed: theme.Text, Disabled: theme.Dim}),
		widget.ButtonOpts.TextPadding(&widget.Insets{Left: int(10 * app.scale), Right: int(10 * app.scale), Top: int(3 * app.scale), Bottom: int(3 * app.scale)}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { clicked() }),
	)
}
