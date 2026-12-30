package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/syntax/units"

	"github.com/wolfgarnet/codegrasp/ask"
	"github.com/wolfgarnet/codegrasp/browse"
	"github.com/wolfgarnet/codegrasp/codeview"
	"github.com/wolfgarnet/codegrasp/github"
	"github.com/wolfgarnet/codegrasp/navigate"
	"github.com/wolfgarnet/codegrasp/review"
	"github.com/wolfgarnet/codegrasp/store"
)

// Kinds of question about code read while browsing.
const (
	kindExplain = "explain"
	kindWhy     = "why"
	kindUsage   = "usage"
	kindImprove = "improve"
)

// The most of each that goes with a question.
const (
	maxCallers    = 15
	maxCallees    = 20
	maxHistory    = 5
	maxBodyLines  = 10
	maxPullBodies = 2
)

// keptAnswer says how a first answer is kept: about what, and the code's
// hash when asked.
type keptAnswer struct {
	path   string
	symbol string
	kind   string
	hash   string
}

// lineRange is lines of a file, diff line indexes first to last, that an
// answer can be saved on as a note.
type lineRange struct {
	first int
	last  int
}

// readingKinds are the questions offered on code read, in menu order.
func (app *app) readingKinds(name string) []struct{ kind, label, question string } {
	return []struct{ kind, label, question string }{
		{kindExplain, "Explain " + name, app.explain.Unit},
		{kindWhy, "Why is " + name + " here?", app.explain.Why},
		{kindUsage, "How is " + name + " used?", app.explain.Usage},
		{kindImprove, "Improve " + name, app.explain.Improve},
	}
}

// readingItems are the AI's entries on a file browsed: the questions about
// the unit around the line, and about the selection.
func (app *app) readingItems(target codeview.Target, unit unitAsk, hasUnit bool) []codeview.MenuItem {
	var items []codeview.MenuItem
	if target.Selection != "" {
		selected := app.readingSelection(target, unit, hasUnit)
		items = append(items,
			codeview.MenuItem{Label: "Explain the selection", Action: func() { app.askNowAbout(selected, app.explain.Selection) }},
			codeview.MenuItem{Label: "Ask about the selection…", Action: func() { app.startAskAbout(selected) }},
		)
		if first, last, _, ok := app.view.SelectedLines(); ok {
			items = append(items, codeview.MenuItem{Label: "Change request on the selection…", Action: func() {
				app.requestOn(target.File, first, last, "the selection")
			}})
		}
	}
	if !hasUnit {
		return items
	}
	read := app.readingTarget(target.File, unit)
	for _, question := range app.readingKinds(unit.name) {
		items = append(items, codeview.MenuItem{Label: question.label, Action: func() { app.askReading(read, question.kind, question.question) }})
	}
	return append(items,
		codeview.MenuItem{Label: "Ask about " + unit.name + "…", Action: func() { app.startAskAbout(read) }},
		codeview.MenuItem{Label: "Change request on " + unit.name + "…", Action: func() {
			app.openRequestEditor(target.File, app.newRequest(target.File, unit.first, unit.last, read.symbol), "", unit.name)
		}},
	)
}

// readingTarget is a unit of a file browsed, to ask about as code read:
// nothing of the review, and with what calls it and what it calls, the
// notes on it, and, gathered as it is asked, its history.
func (app *app) readingTarget(file *review.File, unit unitAsk) askTarget {
	target := unit.askTarget
	context := target.context
	context.Reviewing, context.Pull, context.Commits, context.Threads, context.Change = "", "", "", "", ""
	context.Reading = true
	path := file.Diff.Path()
	symbol := unitSymbol(file, unit)
	first, last := file.Diff.Lines[unit.first].New, file.Diff.Lines[unit.last].New
	target.key = "read:" + path + ":" + symbol
	target.context = context
	target.symbol, target.hash = symbol, linesHash(file, unit.first, unit.last)
	target.lines = &lineRange{first: unit.first, last: unit.last}
	target.calls = app.callsFor(path, symbol)
	target.gather = app.historyGatherer(path, first, last)
	return target
}

// readingSelection is the selection in a file browsed, with the unit
// around it as code read.
func (app *app) readingSelection(target codeview.Target, unit unitAsk, hasUnit bool) askTarget {
	selected := app.selectionTarget(target, nil)
	if hasUnit {
		around := app.readingTarget(target.File, unit)
		selected.context, selected.calls, selected.gather = around.context, around.calls, around.gather
	} else {
		selected.context.Reviewing = ""
		selected.context.Reading = true
	}
	selected.context.Selection = target.Selection
	if first, last, _, ok := app.view.SelectedLines(); ok {
		selected.lines = &lineRange{first: first, last: last}
	}
	return selected
}

// unitSymbol names a unit as answers are kept by: its Go declaration, or
// the unit's name.
func unitSymbol(file *review.File, unit unitAsk) string {
	if path.Ext(file.Diff.NewPath) == ".go" {
		newSide := file.Diff.Text(diff.New)
		if name, ok := units.GoSymbol(newSide.Source, file.Diff.Lines[unit.first].New-1); ok {
			return name
		}
	}
	return unit.name
}

// linesHash is the hash of lines' text, diff line indexes first to last:
// another hash later says they changed.
func linesHash(file *review.File, first int, last int) string {
	hash := sha256.New()
	for _, line := range file.Diff.Lines[first : last+1] {
		hash.Write([]byte(line.Text + "\n"))
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// callsFor gives, once the call graph is built, where a Go declaration is
// called from and what it calls, written out; nil for no Go function.
func (app *app) callsFor(file string, symbol string) func() (string, string) {
	navigator := app.navigator
	if navigator == nil || navigator.index == nil || path.Ext(file) != ".go" {
		return nil
	}
	var at navigate.Location
	found := false
	for _, declared := range navigator.index.Symbols() {
		if declared.Path == file && declared.Name == symbol && (declared.Kind == "func" || declared.Kind == "method") {
			at, found = declared.Location, true
			break
		}
	}
	if !found {
		return nil
	}
	return func() (string, string) {
		calls := navigator.calls
		if calls == nil {
			return "", ""
		}
		callers, _, _ := calls.Callers(at.Path, at.Line, at.Column)
		callees, _, _ := calls.Callees(at.Path, at.Line, at.Column)
		return callsText(callers, maxCallers, true), callsText(callees, maxCallees, false)
	}
}

// callsText writes calls out, one a line: a caller's site and code, or a
// callee and where it is declared.
func callsText(calls []navigate.Call, most int, sites bool) string {
	var builder strings.Builder
	for index, call := range calls {
		if index == most {
			fmt.Fprintf(&builder, "(and %d more)\n", len(calls)-most)
			break
		}
		if sites {
			fmt.Fprintf(&builder, "%s:%d in %s: %s\n", call.Path, call.Line, call.Function, strings.TrimSpace(call.Text))
		} else {
			fmt.Fprintf(&builder, "%s (%s:%d)\n", call.Function, call.Path, call.Line)
		}
	}
	return builder.String()
}

// historyGatherer reads, when asked, the commits that last changed lines
// first to last of a file browsed, with the pull requests they came in
// by where gh finds them. It runs in the background.
func (app *app) historyGatherer(file string, first int, last int) func() string {
	if app.browser == nil {
		return nil
	}
	top, revision := app.browser.top, app.browser.revision
	client := github.Client{Program: app.ghProgram, Directory: top}
	return func() string {
		commits, err := browse.LineHistory(top, revision, file, first, last, maxHistory)
		if err != nil {
			return ""
		}
		return historyText(commits, client)
	}
}

// historyText writes commits out, each with its message cut, and the pull
// requests it came in by.
func historyText(commits []browse.Commit, client github.Client) string {
	var builder strings.Builder
	pullsAsked := 0
	for _, commit := range commits {
		fmt.Fprintf(&builder, "- %s %s %s: %s\n", commit.Short, commit.When.Format("2006-01-02"), commit.Author, commit.Subject)
		writeIndented(&builder, commit.Body, "    ")
		if pullsAsked == maxPullBodies {
			continue
		}
		pullsAsked++
		pulls, err := client.CommitPulls(commit.Hash)
		if err != nil {
			pullsAsked = maxPullBodies // no gh, or not on GitHub: no use asking again
			continue
		}
		for _, pull := range pulls {
			fmt.Fprintf(&builder, "    Pull request #%d: %s\n", pull.Number, pull.Title)
			writeIndented(&builder, pull.Body, "      ")
		}
	}
	return builder.String()
}

// writeIndented writes text set in by indent, cut to maxBodyLines.
func writeIndented(builder *strings.Builder, text string, indent string) {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return
	}
	for index, line := range lines {
		if index == maxBodyLines {
			builder.WriteString(indent + "…\n")
			return
		}
		builder.WriteString(indent + strings.TrimRight(line, "\r") + "\n")
	}
}

// askReading asks a kind of question about code read: the kept answer at
// once when there is one, else the agent, once the module's calls are
// worked out when the code is a Go function.
func (app *app) askReading(target askTarget, kind string, question string) {
	path := target.file.Diff.Path()
	if app.answers != nil {
		if kept, ok := app.answers.Latest(path, target.symbol, kind); ok {
			target.keep = &keptAnswer{path: path, symbol: target.symbol, kind: kind, hash: target.hash}
			app.showKept(target, kept)
			return
		}
	}
	target.keep = &keptAnswer{path: path, symbol: target.symbol, kind: kind, hash: target.hash}
	app.askWithCalls(target, question)
}

// askWithCalls asks, the calls first worked out when the target needs
// them and they aren't yet.
func (app *app) askWithCalls(target askTarget, question string) {
	navigator := app.navigator
	if target.calls != nil && (navigator.calls == nil || navigator.callsIndex != navigator.index) {
		navigator.pendingUsage = func() { app.askWithCalls(target, question) }
		app.buildCalls()
		app.notices.Notify("Working out the module's calls first — the question goes when they are")
		return
	}
	if target.calls != nil {
		target.context.Callers, target.context.Callees = target.calls()
	}
	app.askNowAbout(target, question)
}

// showKept shows a kept answer as the conversation so far: a follow-up
// goes on from it, and Ask again asks anew.
func (app *app) showKept(target askTarget, kept store.Answer) {
	panel := app.asker
	if panel.running {
		app.notices.Notify("Still answering — Escape stops it")
		return
	}
	app.resetAsk()
	app.startAskAbout(target)
	panel.turns = []ask.Turn{{Question: kept.Question, Answer: kept.Text}}
	app.askWrite(questionPart, kept.Question)
	app.askWrite(answerPart, kept.Text)
	notice := fmt.Sprintf("Kept answer, by %s on %s · Ask again asks anew", kept.Agent, kept.Written.Format("2006-01-02 15:04"))
	if kept.Hash != target.hash {
		notice = fmt.Sprintf("The code has changed since this answer, by %s on %s: it may be stale · Ask again asks anew",
			kept.Agent, kept.Written.Format("2006-01-02 15:04"))
	}
	app.askWrite(noticePart, notice)
	app.renderAsk()
	app.refreshAskTitle()
}

// askAgain asks the conversation's first question anew, about the code
// as it is now.
func (app *app) askAgain() {
	panel := app.asker
	if len(panel.turns) == 0 || panel.target.key == "" {
		app.notices.Notify("Nothing asked yet to ask again")
		return
	}
	target, question := panel.target, panel.turns[0].Question
	app.askWithCalls(target, question)
}

// keepAnswer keeps the first answer of a conversation that asks to be
// kept.
func (app *app) keepAnswer(answer string) {
	panel := app.asker
	keep := panel.target.keep
	if keep == nil || app.answers == nil || len(panel.turns) != 1 {
		return
	}
	err := app.answers.Keep(store.Answer{
		Path: keep.path, Symbol: keep.symbol, Kind: keep.kind, Question: panel.turns[0].Question,
		Agent: panel.agent.Name, Hash: keep.hash, Text: answer, Written: time.Now(),
	})
	if err != nil {
		app.notices.SetProblem("The answer wasn't kept: " + err.Error())
		return
	}
	if app.outlineOpen() {
		app.listOutline() // its dot
	}
}

// saveAnswerOnLines keeps an answer as a note on the lines it is about.
func (app *app) saveAnswerOnLines(file *review.File, lines lineRange, answer string) {
	note, ok := review.RangeNoteOn(file.Diff, lines.first, lines.last, false)
	if !ok {
		app.notices.Notify("No lines to note the answer on")
		return
	}
	app.anchorNote(file, &note)
	app.saveRangeNote(note, answer)
	app.notices.Notify("Saved the answer as a note on " + fmt.Sprintf("%s:%d", note.Path, note.First))
}
