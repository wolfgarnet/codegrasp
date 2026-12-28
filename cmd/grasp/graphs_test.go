package main

import (
	"context"
	stdimage "image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/menu"

	"github.com/wolfgarnet/codegrasp/codeview"
	"github.com/wolfgarnet/codegrasp/navigate"
)

// graphApp is outlineApp with the top package using the shapes, so there
// are calls and imports between them.
func graphApp(t *testing.T) *app {
	t.Helper()
	application, repository := outlineApp(t)
	write(t, repository, "use.go", "package shapes\n\nimport \"example.com/shapes/shape\"\n\nfunc Use() int {\n\treturn shape.Total(nil)\n}\n\nfunc Twice() int { return Use() + Use() }\n")
	index, err := navigate.Load(context.Background(), repository, repository, nil)
	require.NoError(t, err)
	application.navigator.index = index
	return application
}

// graphLabels are the nodes on show, by label.
func graphLabels(application *app) []string {
	var labels []string
	for _, node := range application.graphs.view.Graph().Nodes {
		labels = append(labels, node.Label)
	}
	return labels
}

// nodeOf is the node with a label.
func nodeOf(t *testing.T, application *app, label string) string {
	t.Helper()
	for _, node := range application.graphs.view.Graph().Nodes {
		if node.Label == label {
			return node.ID
		}
	}
	t.Fatalf("no node %s", label)
	return ""
}

func TestCallGraph(t *testing.T) {
	application := graphApp(t)
	require.True(t, application.browseFile("use.go", 0, false))
	application.openGraph(codeview.GraphCalls)
	assert.Contains(t, application.notices.Notice(), "Working out the module's calls")
	waitForCalls(t, application)
	assert.Contains(t, application.notices.Notice(), "No Go function at line 1", "the top line is the package clause")

	application.view.ShowSourceLine(application.view.File(), 6, 0, 0)
	application.openGraph(codeview.GraphCalls)
	require.True(t, application.graphOpen())
	page := application.graphs
	page.view.SetLocation(stdimage.Rect(0, 0, 1000, 600))
	assert.Equal(t, "Calls of Use · depth 2 · 3 functions", page.heading.Label)
	assert.Equal(t, []string{"Use", "Twice", "Total"}, graphLabels(application))
	total := page.view.Graph().Nodes[2]
	assert.Equal(t, "shape · shape.go:15", total.Detail, "another package says so")
	assert.NotEqual(t, page.view.Graph().Nodes[0].Group, total.Group)

	// A click picks; a double click centres; Backspace goes back.
	application.clickGraphNode(nodeOf(t, application, "Total"), false)
	assert.Equal(t, "shape/shape.go:15 · Enter or Ctrl+click goes there", page.status.Label)
	assert.True(t, application.graphOpen())
	application.enterGraphNode(nodeOf(t, application, "Total"))
	assert.Equal(t, "Calls of Total · depth 2 · 3 functions", page.heading.Label)
	assert.Equal(t, []string{"Total", "Use", "Twice"}, graphLabels(application), "two steps of callers")
	page.depth = 1
	application.callGraph(page)
	assert.Equal(t, []string{"Total", "Use"}, graphLabels(application))
	assert.Equal(t, 1, page.view.Graph().Nodes[1].Cut, "Twice left out, counted on Use")
	page.centre, page.back = page.back[0], nil
	application.callGraph(page)
	assert.Equal(t, "Use", page.view.Graph().Nodes[0].Label)

	// Enter goes to the code, and closes the graph.
	application.goToGraphNode(nodeOf(t, application, "Total"))
	assert.False(t, application.graphOpen())
	assert.Equal(t, "shape/shape.go", application.view.File().Diff.Path())
	assert.Equal(t, 15, application.view.FocusLine())

	// G again on a function alone.
	application.openGraph(codeview.GraphCalls)
	require.True(t, application.graphOpen())
	assert.Contains(t, application.graphs.heading.Label, "Calls of Total")
	application.openGraph(codeview.GraphCalls)
	assert.False(t, application.graphOpen(), "the same key closes it")
}

func TestImportAndTypeGraphs(t *testing.T) {
	application := graphApp(t)
	require.True(t, application.browseFile("use.go", 0, false))
	application.openGraph(codeview.GraphImports)
	require.True(t, application.graphOpen())
	page := application.graphs
	assert.Equal(t, "Imports · 2 packages of the module", page.heading.Label)
	assert.Equal(t, []string{"shapes", "shape"}, graphLabels(application))
	shown := page.view.Graph()
	assert.Equal(t, "example.com/shapes", shown.Centre, "the package on show")
	require.Len(t, shown.Edges, 1)

	// A double click on a package shows its types.
	application.enterGraphNode("example.com/shapes/shape")
	assert.Equal(t, codeview.GraphTypes, page.kind)
	assert.Equal(t, "Types of package shape · 3 types", page.heading.Label)
	assert.ElementsMatch(t, []string{"Shape", "Circle", "Square"}, graphLabels(application))
	var implements int
	for _, edge := range page.view.Graph().Edges {
		if edge.Label == "implements" && edge.Dashed {
			implements++
		}
	}
	assert.Equal(t, 2, implements, "Circle and Square are shapes")
	application.clickGraphNode(nodeOf(t, application, "Square"), true)
	assert.False(t, application.graphOpen(), "Ctrl+click goes straight to the code")
	assert.Equal(t, "shape/square.go", application.view.File().Diff.Path())

	application.openGraph(codeview.GraphTypes)
	assert.Contains(t, application.graphs.heading.Label, "Types of package shape", "of the file on show")
	require.True(t, application.browseFile("go.mod", 0, false))
	application.graphs.open = false
	application.openGraph(codeview.GraphTypes)
	assert.False(t, application.graphOpen())
	assert.Contains(t, application.notices.Notice(), "show one first")
}

func TestGraphsWaitForTheIndex(t *testing.T) {
	application := graphApp(t)
	application.navigator.index = nil
	application.openGraph(codeview.GraphImports)
	assert.False(t, application.graphOpen())
	assert.Contains(t, application.notices.Notice(), "Still indexing")
}

// menuNames are a menu's items by name, separators as "-", off ones in
// brackets.
func menuNames(items []menu.Item) []string {
	var names []string
	for _, item := range items {
		switch {
		case item.Name == "":
			names = append(names, "-")
		case item.Off:
			names = append(names, "("+item.Name+")")
		default:
			names = append(names, item.Name)
		}
	}
	return names
}

// runItem runs the item with a name.
func runItem(t *testing.T, items []menu.Item, name string) {
	t.Helper()
	for _, item := range items {
		if item.Name == name {
			item.Run()
			return
		}
	}
	t.Fatalf("no item %s in %v", name, menuNames(items))
}

func TestGraphMenu(t *testing.T) {
	application := graphApp(t)
	application.newNavigatorPanel(application.face)
	require.True(t, application.browseFile("use.go", 0, false))
	application.view.ShowSourceLine(application.view.File(), 6, 0, 0)
	application.openGraph(codeview.GraphCalls)
	waitForCalls(t, application)
	require.True(t, application.graphOpen())
	page := application.graphs

	assert.Equal(t, []string{
		"Fit the graph in", "Zoom in", "Zoom out", "-",
		"A step further", "A step less", "(Back)", "-",
		"(Calls)", "Imports", "Types",
	}, menuNames(application.graphMenuItems("")), "on no node: the graph's")
	runItem(t, application.graphMenuItems(""), "A step less")
	assert.Equal(t, 1, page.depth)

	use := nodeOf(t, application, "Use")
	assert.Equal(t, []string{
		"Go to the code", "(Centre the graph on Use)", "-", "Find callers", "Find callees", "-",
		"Explain Use", "Why is Use here?", "How is Use used?", "Improve Use", "Ask about Use…", "Change request on Use…",
		"-", "Copy use.go:5",
	}, menuNames(application.graphMenuItems(use)), "on a function: its own")

	runItem(t, application.graphMenuItems(nodeOf(t, application, "Twice")), "Find callees")
	assert.False(t, application.graphOpen())
	require.True(t, application.navigator.panelOpen)
	assert.Contains(t, application.navigator.panelTitle.Label, "Twice calls 1 function")

	application.openGraph(codeview.GraphCalls)
	require.True(t, application.graphOpen())
	runItem(t, application.graphMenuItems(nodeOf(t, application, "Total")), "Change request on Total…")
	assert.False(t, application.graphOpen(), "the request is written beside the code")
	assert.Equal(t, "shape/shape.go", application.view.File().Diff.Path())
	assert.True(t, application.editor.isOpen())

	application.openGraph(codeview.GraphImports)
	assert.Equal(t, []string{"Go to the code", "Types of shape", "-", "Copy shape/shape.go:1"},
		menuNames(application.graphMenuItems("example.com/shapes/shape")), "a package has no questions")
	application.enterGraphNode("example.com/shapes/shape")
	assert.Contains(t, menuNames(application.graphMenuItems(nodeOf(t, application, "Shape"))), "Find implementations")
}
