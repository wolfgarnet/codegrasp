package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/navigate"
)

// Kinds of usage asked for from the context menu.
const (
	usageImplementations = "implementations"
	usageCallers         = "callers"
	usageCallees         = "callees"
)

// callsResult is a call graph built in the background, for the index it
// was built from.
type callsResult struct {
	index *navigate.Index
	calls *navigate.Calls
	err   error
}

// usageItems are the context menu's entries for what an identifier
// names: implementations of a type or method, callers and callees of a
// function or method.
func (app *app) usageItems(request codeview.Request) []codeview.MenuItem {
	index := app.navigator.index
	if index == nil {
		return nil
	}
	kind := index.Kind(request.Path, request.Line, request.Column)
	var items []codeview.MenuItem
	ask := func(label string, usage string) {
		items = append(items, codeview.MenuItem{Label: label, Action: func() { app.showUsage(usage, request) }})
	}
	if kind == "type" || kind == "method" {
		ask("Find implementations", usageImplementations)
	}
	if kind == "func" || kind == "method" {
		ask("Find callers", usageCallers)
		ask("Find callees", usageCallees)
	}
	return items
}

// showUsage lists a usage of the identifier at request in the references
// panel. Calls wait for the call graph, built on first need.
func (app *app) showUsage(usage string, request codeview.Request) {
	navigator := app.navigator
	if app.browsing() && app.browser.revision != "" {
		app.notices.Notify("Go navigation works in the working tree: run goreview browse to browse it")
		return
	}
	if navigator.index == nil {
		app.notices.Notify("Still indexing Go code — try again in a moment")
		return
	}
	if usage == usageImplementations {
		found, name, ok := navigator.index.Implementations(request.Path, request.Line, request.Column)
		if !ok {
			app.notices.Notify("No Go type or method there")
			return
		}
		items := make([]referenceItem, len(found))
		for index, reference := range found {
			items[index] = referenceItem{Reference: reference}
		}
		app.showUsageList(usage, name, items)
		return
	}
	if navigator.calls == nil || navigator.callsIndex != navigator.index {
		navigator.pendingUsage = func() { app.showUsage(usage, request) }
		app.buildCalls()
		app.notices.Notify("Working out the module's calls — they show when ready")
		return
	}
	var calls []navigate.Call
	var name string
	var ok bool
	if usage == usageCallers {
		calls, name, ok = navigator.calls.Callers(request.Path, request.Line, request.Column)
	} else {
		calls, name, ok = navigator.calls.Callees(request.Path, request.Line, request.Column)
	}
	if !ok {
		app.notices.Notify("No Go function there")
		return
	}
	items := make([]referenceItem, len(calls))
	for index, call := range calls {
		items[index] = referenceItem{Reference: navigate.Reference{Location: call.Location, Text: call.Text}, function: call.Function}
	}
	app.showUsageList(usage, name, items)
}

// showUsageList fills the references panel with a usage's places.
func (app *app) showUsageList(usage string, name string, references []referenceItem) {
	if len(references) == 0 {
		app.notices.Notify(fmt.Sprintf("No %s of %s in the module", usage, name))
		return
	}
	count := len(references)
	noun := strings.TrimSuffix(usage, "s")
	if count != 1 {
		noun = usage
	}
	title := fmt.Sprintf("%d %s of %s", count, noun, name)
	if usage == usageCallees {
		title = fmt.Sprintf("%s calls %d function", name, count)
		if count != 1 {
			title += "s"
		}
	}
	app.fillReferences(title, name, references)
}

// buildCalls builds the call graph of the index in the background,
// unless one is being built for it.
func (app *app) buildCalls() {
	navigator := app.navigator
	index := navigator.index
	if navigator.callsBuilding == index {
		return
	}
	if navigator.callsCancel != nil {
		navigator.callsCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	navigator.callsCancel = cancel
	navigator.callsBuilding = index
	results := make(chan callsResult, 1)
	navigator.callsResults = results
	go func() {
		calls, err := index.Calls(ctx)
		if ctx.Err() != nil {
			return // superseded
		}
		results <- callsResult{index: index, calls: calls, err: err}
	}()
}

// pollCalls takes a finished call graph, on the UI's goroutine, and
// answers the question that waited for it.
func (app *app) pollCalls() {
	navigator := app.navigator
	if navigator == nil || navigator.callsResults == nil {
		return
	}
	select {
	case result := <-navigator.callsResults:
		navigator.callsResults, navigator.callsBuilding = nil, nil
		pending := navigator.pendingUsage
		navigator.pendingUsage = nil
		if result.err != nil {
			app.notices.SetProblem("Working out the calls failed: " + result.err.Error())
			return
		}
		navigator.calls, navigator.callsIndex = result.calls, result.index
		if pending != nil && result.index == navigator.index {
			pending()
		}
	default:
	}
}
