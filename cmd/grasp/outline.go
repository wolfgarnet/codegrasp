package main

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/markdown"

	"github.com/wolfgarnet/codegrasp/navigate"
)

// outlinePane is the Go declarations in the left pane, in place of the
// tree: the module's by package, or one file's.
type outlinePane struct {
	// file is the file outlined, "" for the module.
	file string
	// open are the packages unfolded, by folder.
	open    map[string]bool
	symbols []navigate.Symbol
	list    *widget.List
}

// outlineRow is a line of the outline: a package's heading, or a
// declaration.
type outlineRow struct {
	heading bool
	folder  string
	pkg     string
	count   int
	open    bool
	symbol  navigate.Symbol
	depth   int
	// underType says a method is listed under its type, so shows its own
	// name alone.
	underType bool
}

// kindOrder is the order of declarations in a package: types, each with
// its methods, then functions, constants and variables.
var kindOrder = map[string]int{"type": 0, "method": 1, "func": 2, "const": 3, "var": 4}

// outlineSymbols are the module's declarations to outline: in its own
// files, tests left out.
func outlineSymbols(symbols []navigate.Symbol) []navigate.Symbol {
	var kept []navigate.Symbol
	for _, symbol := range symbols {
		if strings.HasPrefix(symbol.Path, "/") || strings.HasSuffix(symbol.Path, "_test.go") {
			continue
		}
		kept = append(kept, symbol)
	}
	return kept
}

// toggleOutline is O, the module's outline, and o, the file on show's;
// again, the tree back.
func (app *app) toggleOutline(file bool) {
	browser := app.browser
	wanted := ""
	if file {
		wanted = browser.shown
		if wanted == "" || path.Ext(wanted) != ".go" {
			app.notices.Notify("The outline of a file is of a Go file: show one first")
			return
		}
	}
	if browser.outline != nil && browser.outline.file == wanted {
		app.closeOutline()
		return
	}
	navigator := app.navigator
	switch {
	case browser.revision != "":
		app.notices.Notify("The outline is of the working tree: run grasp browse to browse it")
		return
	case navigator == nil || navigator.index == nil:
		message := "Still indexing Go code — try again in a moment"
		if navigator != nil && navigator.unavailable != "" {
			message = navigator.unavailable
		}
		app.notices.Notify(message)
		return
	}
	symbols := outlineSymbols(navigator.index.Symbols())
	if file {
		var own []navigate.Symbol
		for _, symbol := range symbols {
			if symbol.Path == wanted {
				own = append(own, symbol)
			}
		}
		symbols = own
	}
	if len(symbols) == 0 {
		app.notices.Notify("No Go declarations to outline")
		return
	}
	pane := &outlinePane{file: wanted, open: map[string]bool{}, symbols: symbols}
	pane.list = app.leftKit().List(0,
		func(entry any) string { return app.outlineLabel(entry.(*outlineRow)) },
		func(entry any) { app.pickOutline(entry.(*outlineRow)) },
		widget.ListOpts.AllowReselect(),
		widget.ListOpts.EntryProcessBBCode(true), // the kinds take their own colour
	)
	if folders := pane.folders(); len(folders) == 1 {
		pane.open[folders[0]] = true // one package: nothing to unfold
	}
	browser.outline, browser.history, browser.marks, browser.requests = pane, nil, nil, nil
	app.listOutline()
	app.placeBrowsePane()
}

// outlineOpen says the outline is on show, for Escape.
func (app *app) outlineOpen() bool {
	return app.browsing() && app.browser.outline != nil
}

// closeOutline puts the tree back.
func (app *app) closeOutline() {
	app.browser.outline = nil
	app.placeBrowsePane()
}

// folders are the packages' folders, by name.
func (pane *outlinePane) folders() []string {
	var folders []string
	for _, symbol := range pane.symbols {
		folder := path.Dir(symbol.Path)
		if !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	slices.Sort(folders)
	return folders
}

// rows are the outline's lines: one file's declarations in line order;
// the module's under a heading per package, folded unless opened.
func (pane *outlinePane) rows() []*outlineRow {
	if pane.file != "" {
		ordered := slices.Clone(pane.symbols)
		slices.SortStableFunc(ordered, func(first navigate.Symbol, second navigate.Symbol) int { return first.Line - second.Line })
		var rows []*outlineRow
		for _, symbol := range ordered {
			rows = append(rows, &outlineRow{symbol: symbol})
		}
		return rows
	}
	var rows []*outlineRow
	for _, folder := range pane.folders() {
		var own []navigate.Symbol
		for _, symbol := range pane.symbols {
			if path.Dir(symbol.Path) == folder {
				own = append(own, symbol)
			}
		}
		open := pane.open[folder]
		rows = append(rows, &outlineRow{heading: true, folder: folder, pkg: own[0].Package, count: len(own), open: open})
		if open {
			rows = append(rows, packageRows(own)...)
		}
	}
	return rows
}

// packageRows are a package's declarations: each type followed by its
// methods, then functions, constants and variables, each by name.
// Methods of a type declared elsewhere come after the functions.
func packageRows(symbols []navigate.Symbol) []*outlineRow {
	types := map[string]bool{}
	for _, symbol := range symbols {
		if symbol.Kind == "type" {
			types[symbol.Name] = true
		}
	}
	sortKey := func(symbol navigate.Symbol) (int, string) {
		receiver, method, isMethod := strings.Cut(symbol.Name, ".")
		switch {
		case symbol.Kind == "type":
			return 0, symbol.Name
		case isMethod && types[receiver]:
			return 0, receiver + "\x00" + method
		case isMethod:
			return kindOrder["func"], symbol.Name
		}
		return kindOrder[symbol.Kind], symbol.Name
	}
	ordered := slices.Clone(symbols)
	slices.SortStableFunc(ordered, func(first navigate.Symbol, second navigate.Symbol) int {
		firstGroup, firstName := sortKey(first)
		secondGroup, secondName := sortKey(second)
		if firstGroup != secondGroup {
			return firstGroup - secondGroup
		}
		return strings.Compare(firstName, secondName)
	})
	rows := make([]*outlineRow, len(ordered))
	for index, symbol := range ordered {
		receiver, _, isMethod := strings.Cut(symbol.Name, ".")
		under := symbol.Kind == "method" && isMethod && types[receiver]
		rows[index] = &outlineRow{symbol: symbol, depth: 1, underType: under}
		if under {
			rows[index].depth = 2
		}
	}
	return rows
}

// listOutline lists the outline's rows.
func (app *app) listOutline() {
	pane := app.browser.outline
	rows := pane.rows()
	entries := make([]any, len(rows))
	for index, row := range rows {
		entries[index] = row
	}
	pane.list.SetEntries(entries)
}

// outlineLabel is a line of the outline: a package's folder and name,
// or a declaration's kind and name.
func (app *app) outlineLabel(row *outlineRow) string {
	if row.heading {
		fold := "► "
		if row.open {
			fold = "▼ "
		}
		folder := row.folder
		if folder == "." {
			folder = "(top)"
		}
		return app.listMark(fold) + markdown.Text(folder, "") + app.listMark(fmt.Sprintf(" %s (%d)", row.pkg, row.count))
	}
	name := row.symbol.Name
	if _, method, ok := strings.Cut(name, "."); ok && row.underType {
		name = method
	}
	label := strings.Repeat("  ", row.depth) + app.listMark(fmt.Sprintf("%-6s", row.symbol.Kind)) + " " + name
	if app.answers != nil && app.answers.Has(row.symbol.Path, row.symbol.Name) {
		label += " " + markdown.Text("•", hexColour(app.theme.Accent)) // an answer is kept about it
	}
	return label
}

// pickOutline folds or unfolds a package, or goes to a declaration.
func (app *app) pickOutline(row *outlineRow) {
	pane := app.browser.outline
	if row.heading {
		pane.open[row.folder] = !pane.open[row.folder]
		app.listOutline()
		return
	}
	app.jump(row.symbol.Location)
}
