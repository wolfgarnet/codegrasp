package main

import (
	"fmt"
	stdimage "image"
	"path"
	"slices"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/graph"
	"github.com/wolfgarnet/pixframe/keys"
	"github.com/wolfgarnet/pixframe/menu"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/navigate"
)

const (
	// graphDepth is how many steps of calls each way a call graph shows
	// at first; graphDeepest, the most + goes to.
	graphDepth   = 2
	graphDeepest = 6
	// graphMost is the most functions a call graph shows; the rest are
	// counted on the function they hang from.
	graphMost = 60
)

// graphPage shows a graph of the module over the window: the calls
// around a function, the packages' imports, or a package's types.
type graphPage struct {
	ui      *ebitenui.UI
	page    *widget.Container
	heading *widget.Text
	status  *widget.Text
	view    *graph.View
	kind    codeview.Graph
	// centre is the function a call graph is about, depth how far it
	// goes, and back the functions centred before, for Backspace.
	centre navigate.Function
	depth  int
	back   []navigate.Function
	// file is a file of the package a type graph is of.
	file string
	// places are where each node's code is, by node.
	places map[string]navigate.Location
	open   bool
	// opening says it opened this tick, so the key that opened it
	// doesn't close it.
	opening bool
}

// graphOpen says a graph is on show.
func (app *app) graphOpen() bool {
	return app.graphs != nil && app.graphs.open
}

// openGraph shows a graph asked for by its key while browsing: the same
// key again closes it.
func (app *app) openGraph(kind codeview.Graph) {
	if app.graphOpen() && app.graphs.kind == kind {
		app.graphs.open = false
		return
	}
	navigator := app.navigator
	switch {
	case app.browser != nil && app.browser.revision != "":
		app.notices.Notify("Graphs are of the working tree: run goreview browse to browse it")
		return
	case navigator == nil || navigator.index == nil:
		message := "Still indexing Go code — try again in a moment"
		if navigator != nil && navigator.unavailable != "" {
			message = navigator.unavailable
		}
		app.notices.Notify(message)
		return
	}
	shown := ""
	if app.browser != nil {
		shown = app.browser.shown
	}
	switch kind {
	case codeview.GraphImports:
		app.showGraph(kind, func(page *graphPage) { app.importGraph(page) })
	case codeview.GraphTypes:
		if path.Ext(shown) != ".go" {
			app.notices.Notify("T shows the types of the package of a Go file: show one first")
			return
		}
		app.showGraph(kind, func(page *graphPage) {
			page.file = shown
			app.typeGraph(page)
		})
	case codeview.GraphCalls:
		if path.Ext(shown) != ".go" {
			app.notices.Notify("G shows the calls of a Go function: show one first")
			return
		}
		if navigator.calls == nil || navigator.callsIndex != navigator.index {
			navigator.pendingUsage = func() { app.openGraph(kind) }
			app.buildCalls()
			app.notices.Notify("Working out the module's calls — the graph shows when ready")
			return
		}
		line := app.view.FocusLine()
		function, ok := navigator.calls.FunctionAround(shown, line)
		if !ok {
			app.notices.Notify(fmt.Sprintf("No Go function at line %d", line))
			return
		}
		app.showGraph(kind, func(page *graphPage) {
			page.centre, page.depth, page.back = function, graphDepth, nil
			app.callGraph(page)
		})
	}
}

// showGraph opens the page, made on first need, and fills it.
func (app *app) showGraph(kind codeview.Graph, fill func(page *graphPage)) {
	if app.graphs == nil {
		app.graphs = app.newGraphPage()
	}
	page := app.graphs
	page.kind = kind
	page.status.Label = ""
	fill(page)
	page.open, page.opening = true, !page.open
}

// newGraphPage makes the page: a heading, the graph, a line of what was
// picked, and the keys.
func (app *app) newGraphPage() *graphPage {
	theme, scale, face := app.theme, app.scale, app.face
	padding := &widget.Insets{Left: int(widgets.EntryPadding * scale), Right: int(widgets.EntryPadding * scale), Top: int(4 * scale), Bottom: int(4 * scale)}
	line := func(label string) *widget.Text {
		return widget.NewText(widget.TextOpts.Text(label, face, theme.Dim), widget.TextOpts.Padding(padding))
	}
	page := &graphPage{
		heading: widget.NewText(widget.TextOpts.Text("", face, theme.Text), widget.TextOpts.Padding(padding)),
		status:  line(""),
		view:    graph.New(app.kit),
	}
	page.view.OnClick = func(node string) { app.clickGraphNode(node, pixframe.HeldModifiers().Control) }
	page.view.OnDoubleClick = func(node string) { app.enterGraphNode(node) }
	page.page = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true, false, false}),
		)),
	)
	page.page.AddChild(
		page.heading,
		page.view,
		page.status,
		line("a click picks · Enter or Ctrl+click goes to the code · a right-click shows what can be done · a double click centres a call graph on it, or shows a package's types · + − depth · Backspace back · f fit · G calls · I imports · T types · Escape closes"),
	)
	page.ui = app.kit.WindowModal(page.page)
	return page
}

// callGraph fills the page with the calls around its centre.
func (app *app) callGraph(page *graphPage) {
	page.status.Label = ""
	around := app.navigator.calls.Around(page.centre, page.depth, graphMost)
	shown := graph.Graph{Centre: around.Centre}
	page.places = map[string]navigate.Location{}
	packages := []string{page.centre.Package}
	for _, function := range around.Functions {
		group := slices.Index(packages, function.Package)
		if group < 0 {
			group = len(packages)
			packages = append(packages, function.Package)
		}
		detail := path.Base(function.Path) + fmt.Sprintf(":%d", function.Line)
		if function.Package != page.centre.Package {
			detail = function.Package + " · " + detail
		}
		shown.Nodes = append(shown.Nodes, graph.Node{ID: function.Key, Label: function.Name, Detail: detail, Group: group, Cut: around.Cut[function.Key]})
		page.places[function.Key] = function.Location
	}
	for _, link := range around.Links {
		shown.Edges = append(shown.Edges, graph.Edge{From: link.From, To: link.To, Dashed: link.Interface})
	}
	page.view.SetGraph(shown)
	noun := "functions"
	if len(around.Functions) == 1 {
		noun = "function"
	}
	page.heading.Label = fmt.Sprintf("Calls of %s · depth %d · %d %s", page.centre.Name, page.depth, len(around.Functions), noun)
	if len(around.Cut) > 0 {
		page.heading.Label += " · more left out, counted on the boxes"
	}
	if len(around.Functions) == 1 {
		page.status.Label = page.centre.Name + " calls nothing of the module, and nothing of it calls " + page.centre.Name
	}
}

// importGraph fills the page with the module's packages and which import
// which, the package on show at the centre.
func (app *app) importGraph(page *graphPage) {
	imports := app.navigator.index.Imports()
	shown := graph.Graph{}
	page.places = map[string]navigate.Location{}
	folder := ""
	if app.browser != nil && app.browser.shown != "" {
		folder = path.Dir(app.browser.shown)
	}
	for _, pkg := range imports.Packages {
		label := pkg.Folder
		if label == "." {
			label = pkg.Name
		}
		files := "files"
		if pkg.Files == 1 {
			files = "file"
		}
		shown.Nodes = append(shown.Nodes, graph.Node{ID: pkg.Path, Label: label, Detail: fmt.Sprintf("%s · %d %s", pkg.Name, pkg.Files, files)})
		page.places[pkg.Path] = navigate.Location{Path: pkg.File, Line: 1}
		if pkg.Folder == folder {
			shown.Centre = pkg.Path
		}
	}
	for _, link := range imports.Imports {
		shown.Edges = append(shown.Edges, graph.Edge{From: link.From, To: link.To})
	}
	page.view.SetGraph(shown)
	page.heading.Label = fmt.Sprintf("Imports · %d packages of the module", len(imports.Packages))
}

// typeGraph fills the page with the types of the package of its file:
// which embed which, and which implement which interfaces.
func (app *app) typeGraph(page *graphPage) {
	types, ok := app.navigator.index.TypeGraph(page.file)
	page.places = map[string]navigate.Location{}
	if !ok {
		page.view.SetGraph(graph.Graph{})
		page.heading.Label = "Types of " + path.Dir(page.file)
		page.status.Label = page.file + " is not in the Go index"
		return
	}
	shown := graph.Graph{}
	groups := map[string]int{"struct": 0, "interface": 1, "type": 2}
	for _, node := range types.Types {
		detail := node.Kind
		if node.Outside {
			detail = node.Package + " · " + detail
		}
		shown.Nodes = append(shown.Nodes, graph.Node{ID: node.Key, Label: node.Name, Detail: detail, Group: groups[node.Kind]})
		page.places[node.Key] = node.Location
	}
	for _, link := range types.Links {
		edge := graph.Edge{From: link.From, To: link.To, Label: "implements", Dashed: true}
		if link.Embeds {
			edge.Label, edge.Dashed = "embeds", false
		}
		shown.Edges = append(shown.Edges, edge)
	}
	page.view.SetGraph(shown)
	page.heading.Label = fmt.Sprintf("Types of package %s · %d types", types.Package, len(types.Types))
	page.status.Label = "Arrows: what embeds what, and, dashed, what implements which interface"
}

// clickGraphNode picks a node, or with Ctrl held goes to its code, as
// Ctrl+click goes to a definition in the code.
func (app *app) clickGraphNode(node string, control bool) {
	if control {
		app.goToGraphNode(node)
		return
	}
	app.pickGraphNode(node)
}

// pickGraphNode says where a node picked is.
func (app *app) pickGraphNode(node string) {
	page := app.graphs
	place, ok := page.places[node]
	if !ok {
		return
	}
	page.status.Label = fmt.Sprintf("%s:%d · Enter or Ctrl+click goes there", place.Path, place.Line)
}

// enterGraphNode goes a step into a node: a call graph centred on it, or
// the types of a package.
func (app *app) enterGraphNode(node string) {
	page := app.graphs
	switch page.kind {
	case codeview.GraphCalls:
		function, ok := app.navigator.calls.Function(node)
		if !ok || function.Key == page.centre.Key {
			return
		}
		page.back = append(page.back, page.centre)
		page.centre = function
		app.callGraph(page)
	case codeview.GraphImports:
		if place, ok := page.places[node]; ok && place.Path != "" {
			page.kind, page.file = codeview.GraphTypes, place.Path
			app.typeGraph(page)
		}
	}
}

// goToGraphNode closes the graph and shows a node's code.
func (app *app) goToGraphNode(node string) {
	place, ok := app.graphs.places[node]
	if !ok || place.Path == "" {
		return
	}
	app.graphs.open = false
	app.jump(place)
}

// updateGraph runs while a graph is the top overlay.
func (app *app) updateGraph() {
	page := app.graphs
	opening := page.opening
	page.opening = false
	view := page.view
	switch {
	case opening:
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		if !view.Escape() {
			page.open = false
		}
		return
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter) && view.Picked() != "":
		app.goToGraphNode(view.Picked())
		return
	case inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && page.kind == codeview.GraphCalls:
		app.graphBack()
	case keys.Typed('+') && page.kind == codeview.GraphCalls && page.depth < graphDeepest:
		page.depth++
		app.callGraph(page)
	case keys.Typed('-') && page.kind == codeview.GraphCalls && page.depth > 1:
		page.depth--
		app.callGraph(page)
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight):
		cursor := stdimage.Pt(ebiten.CursorPosition())
		if cursor.In(view.GetWidget().Rect) {
			app.openGraphMenu(view.NodeAt(cursor), cursor)
		}
	case keys.Typed('f'):
		view.Fit()
	case keys.Typed('G'), keys.Typed('I'), keys.Typed('T'):
		kind := map[bool]codeview.Graph{true: codeview.GraphImports, false: codeview.GraphTypes}[keys.Typed('I')]
		if keys.Typed('G') {
			kind = codeview.GraphCalls
		}
		page.open = page.kind != kind
		if page.open {
			app.openGraph(kind)
		}
		return
	}
	page.ui.Update()
}

// drawGraph draws the graph over the window.
func (app *app) drawGraph(screen *ebiten.Image) {
	if app.graphOpen() {
		app.graphs.ui.Draw(screen)
	}
}

// graphCursor is the hand over a node.
func (app *app) graphCursor(point stdimage.Point) pixframe.Cursor {
	if app.graphs == nil {
		return pixframe.CursorDefault
	}
	return app.graphs.view.CursorAt(point)
}

// openGraphMenu opens the right-click menu at a point: a node's actions,
// or with none under the mouse, the graph's.
func (app *app) openGraphMenu(node string, point stdimage.Point) {
	if node != "" {
		app.graphs.view.Pick(node)
	}
	app.graphMenu.Open(app.graphMenuItems(node), point, app.graphs.view.GetWidget().Rect, false)
}

// graphMenuItems are what can be done with a node, or with the graph
// for "".
func (app *app) graphMenuItems(node string) []menu.Item {
	page := app.graphs
	view := page.view
	calls := page.kind == codeview.GraphCalls
	if node == "" {
		items := []menu.Item{
			{Name: "Fit the graph in", Key: "f", Run: view.Fit},
			{Name: "Zoom in", Key: "Ctrl+wheel", Run: func() { view.ZoomAt(middleOf(view.GetWidget().Rect), 1.25) }},
			{Name: "Zoom out", Key: "Ctrl+wheel", Run: func() { view.ZoomAt(middleOf(view.GetWidget().Rect), 0.8) }},
		}
		if calls {
			items = append(items, menu.Separator,
				menu.Item{Name: "A step further", Key: "+", Off: page.depth >= graphDeepest, Run: func() { page.depth++; app.callGraph(page) }},
				menu.Item{Name: "A step less", Key: "-", Off: page.depth <= 1, Run: func() { page.depth--; app.callGraph(page) }},
				menu.Item{Name: "Back", Key: "Backspace", Off: len(page.back) == 0, Run: func() { app.graphBack() }},
			)
		}
		return append(items, menu.Separator,
			menu.Item{Name: "Calls", Key: "G", Off: calls, Run: func() { app.switchGraph(codeview.GraphCalls) }},
			menu.Item{Name: "Imports", Key: "I", Off: page.kind == codeview.GraphImports, Run: func() { app.switchGraph(codeview.GraphImports) }},
			menu.Item{Name: "Types", Key: "T", Off: page.kind == codeview.GraphTypes, Run: func() { app.switchGraph(codeview.GraphTypes) }},
		)
	}
	place, ok := page.places[node]
	if !ok {
		return nil
	}
	label := node
	for _, shown := range view.Graph().Nodes {
		if shown.ID == node {
			label = shown.Label
		}
	}
	items := []menu.Item{{Name: "Go to the code", Key: "Enter", Run: func() { app.goToGraphNode(node) }}}
	request := codeview.Request{Path: place.Path, Line: place.Line, Column: place.Column}
	usage := func(name string, kind string) menu.Item {
		return menu.Item{Name: name, Run: func() {
			page.open = false
			app.showUsage(kind, request)
		}}
	}
	switch page.kind {
	case codeview.GraphCalls:
		items = append(items,
			menu.Item{Name: "Centre the graph on " + label, Key: "double click", Off: node == page.centre.Key, Run: func() { app.enterGraphNode(node) }},
			menu.Separator, usage("Find callers", usageCallers), usage("Find callees", usageCallees),
		)
	case codeview.GraphImports:
		items = append(items, menu.Item{Name: "Types of " + label, Key: "double click", Run: func() { app.enterGraphNode(node) }})
	case codeview.GraphTypes:
		items = append(items, menu.Separator, usage("Find implementations", usageImplementations))
	}
	if page.kind != codeview.GraphImports {
		items = append(items, menu.Separator)
		for _, question := range app.readingKinds(label) {
			items = append(items, menu.Item{Name: question.label, Run: func() {
				app.onGraphNode(node, func(read askTarget) { app.askReading(read, question.kind, question.question) })
			}})
		}
		items = append(items,
			menu.Item{Name: "Ask about " + label + "…", Run: func() {
				app.onGraphNode(node, func(read askTarget) { app.startAskAbout(read) })
			}},
			menu.Item{Name: "Change request on " + label + "…", Run: func() {
				app.onGraphNode(node, func(read askTarget) {
					app.openRequestEditor(read.file, app.newRequest(read.file, read.lines.first, read.lines.last, read.symbol), "", label)
				})
			}},
		)
	}
	where := fmt.Sprintf("%s:%d", place.Path, place.Line)
	return append(items, menu.Separator, menu.Item{Name: "Copy " + where, Run: func() { app.copyToClipboard(where, "place") }})
}

// onGraphNode goes to a node's code and does something with the unit
// there, as the code's own menu would: the answer shows beside the code.
func (app *app) onGraphNode(node string, do func(read askTarget)) {
	app.goToGraphNode(node)
	file := app.view.File()
	if file == nil {
		return
	}
	line := codeview.LineOfNew(file.Diff.Lines, app.view.FocusLine())
	unit, ok := app.unitTarget(codeview.Target{File: file, Line: line, Change: -1})
	if !ok {
		app.notices.Notify("No code unit found there")
		return
	}
	do(app.readingTarget(file, unit))
}

// graphBack centres the call graph on the function centred before.
func (app *app) graphBack() {
	page := app.graphs
	if len(page.back) == 0 {
		return
	}
	page.centre = page.back[len(page.back)-1]
	page.back = page.back[:len(page.back)-1]
	app.callGraph(page)
}

// switchGraph shows another kind of graph in place of the one on show.
func (app *app) switchGraph(kind codeview.Graph) {
	if app.graphs.kind != kind {
		app.openGraph(kind)
	}
}

// middleOf is a rectangle's middle.
func middleOf(rectangle stdimage.Rectangle) stdimage.Point {
	return rectangle.Min.Add(rectangle.Size().Div(2))
}
