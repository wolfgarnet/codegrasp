package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/codegrasp/navigate"
)

const outlineShapes = `package shape

const Pi = 3

var limit = 10

type Shape interface {
	Area() int
}

func (circle *Circle) Area() int { return Pi * circle.Radius }

type Circle struct{ Radius int }

func Total(shapes []Shape) int { return len(shapes) }

func (square Square) Area() int { return 1 }
`

// outlineApp is marksRepository with a package of shapes and a test
// file, indexed.
func outlineApp(t *testing.T) (*app, string) {
	t.Helper()
	application, repository, _ := marksRepository(t)
	require.NoError(t, os.MkdirAll(filepath.Join(repository, "shape"), 0o755))
	write(t, repository, "shape/shape.go", outlineShapes)
	write(t, repository, "shape/square.go", "package shape\n\n// Square is elsewhere.\ntype Square struct{}\n")
	write(t, repository, "check_test.go", "package shapes\n\nimport \"testing\"\n\nfunc TestCheck(t *testing.T) {}\n")
	index, err := navigate.Load(context.Background(), repository, repository, nil)
	require.NoError(t, err)
	application.navigator.index = index
	return application, repository
}

// outlineLabels are the outline's lines, colours left out.
func outlineLabels(application *app) []string {
	var labels []string
	for _, entry := range application.browser.outline.list.Entries() {
		labels = append(labels, stripColour(application.outlineLabel(entry.(*outlineRow))))
	}
	return labels
}

func TestModuleOutline(t *testing.T) {
	application, _ := outlineApp(t)
	application.toggleOutline(false)
	require.True(t, application.outlineOpen())
	assert.Equal(t, application.browser.outline.list, application.left.Children()[2], "in place of the tree")
	assert.Contains(t, application.browser.heading.Label, "Outline of the module")
	assert.Equal(t, []string{"► (top) shapes (2)", "► shape shape (8)"}, outlineLabels(application), "packages folded; tests left out")

	application.pickOutline(application.browser.outline.list.Entries()[1].(*outlineRow))
	assert.Equal(t, []string{
		"► (top) shapes (2)",
		"▼ shape shape (8)",
		"  type   Circle",
		"    method Area",
		"  type   Shape",
		"  type   Square",
		"    method Area",
		"  func   Total",
		"  const  Pi",
		"  var    limit",
	}, outlineLabels(application), "types with their methods, then functions, constants, variables")

	application.pickOutline(application.browser.outline.list.Entries()[2].(*outlineRow))
	assert.Equal(t, "shape/shape.go", application.view.File().Diff.NewPath, "a declaration opens its file")
	assert.True(t, application.outlineOpen(), "the outline stays")

	application.toggleOutline(false)
	assert.False(t, application.outlineOpen(), "O again: the tree")
}

func TestFileOutline(t *testing.T) {
	application, _ := outlineApp(t)
	require.True(t, application.browseFile("shape/shape.go", 0, false))
	application.toggleOutline(true)
	require.True(t, application.outlineOpen())
	assert.Contains(t, application.browser.heading.Label, "Outline of shape/shape.go")
	assert.Equal(t, []string{
		"const  Pi",
		"var    limit",
		"type   Shape",
		"method Circle.Area",
		"type   Circle",
		"func   Total",
		"method Square.Area",
	}, outlineLabels(application), "in line order")

	application.toggleMarks()
	assert.False(t, application.outlineOpen(), "the marks take its place")
}

func TestOutlineRefuses(t *testing.T) {
	application, _ := outlineApp(t)
	require.True(t, application.browseFile("go.mod", 0, false))
	application.toggleOutline(true)
	assert.False(t, application.outlineOpen())
	assert.Contains(t, application.notices.Notice(), "Go file")

	application.navigator.index = nil
	application.toggleOutline(false)
	assert.Contains(t, application.notices.Notice(), "Still indexing")

	application.browser.revision = "abc"
	application.toggleOutline(false)
	assert.Contains(t, application.notices.Notice(), "working tree")
}

func TestSymbolKind(t *testing.T) {
	tests := []struct {
		query string
		kind  string
		name  string
		ok    bool
	}{
		{query: "type:Square", kind: "type", name: "Square", ok: true},
		{query: "Func: Tot", kind: "func", name: "Tot", ok: true},
		{query: "pkg:", kind: "pkg", ok: true},
		{query: "rows.go:40", ok: false},
		{query: "Square", ok: false},
	}
	for _, test := range tests {
		t.Run(test.query, func(t *testing.T) {
			kind, name, ok := symbolKind(test.query)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.kind, kind)
			assert.Equal(t, test.name, name)
		})
	}
}

func TestKindEntries(t *testing.T) {
	application, _ := outlineApp(t)
	labels := func(kind string, name string) []string {
		var found []string
		for _, entry := range application.kindEntries(kind, name) {
			found = append(found, entry.label)
		}
		return found
	}
	assert.Equal(t, []string{"Circle", "Shape", "Square"}, labels("type", ""), "every type, by name")
	assert.Equal(t, []string{"Total"}, labels("func", "Tot"))
	assert.Contains(t, labels("func", "Area"), "Circle.Area", "methods are functions")
	assert.Equal(t, []string{"Pi"}, labels("const", ""))
	assert.Equal(t, []string{".", "shape"}, labels("pkg", ""))

	packages := application.kindEntries("pkg", "shape")
	require.Len(t, packages, 1)
	assert.Equal(t, "package shape", packages[0].hint)
	packages[0].run()
	require.True(t, application.outlineOpen(), "a package opens the outline")
	assert.Contains(t, strings.Join(outlineLabels(application), "\n"), "▼ shape shape")
	assert.Equal(t, "shape/shape.go", application.view.File().Diff.NewPath)
}

func TestCommandLineKinds(t *testing.T) {
	application, _ := outlineApp(t)
	application.newCommandLine(application.face, filepath.Join(t.TempDir(), "recent.json"))
	line := application.commands
	application.openCommandLine()
	line.input.SetText("type:")
	application.buildCommands()
	assert.Equal(t, []string{"# Symbols · type", "Circle", "Shape", "Square"}, commandLabels(line), "symbols alone, of the kind")
}
