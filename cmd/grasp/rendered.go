package main

import (
	"errors"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe/markdown/document"

	"github.com/wolfgarnet/codegrasp/diff"
	"github.com/wolfgarnet/codegrasp/navigate"
)

// renderedMarkdown shows a Markdown file browsed as a document, in the
// code view's place, until m shows its source.
type renderedMarkdown struct {
	document *document.Document
	// path is the file shown; on says the document is in the view's place.
	path string
	on   bool
}

// isMarkdown says a path is a Markdown file.
func isMarkdown(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// toggleMarkdown switches a Markdown file between rendered and its
// source, or in a review its diff.
func (app *app) toggleMarkdown() {
	file := app.view.File()
	if file == nil || !isMarkdown(file.Diff.Path()) || file.Diff.Status == diff.DeletedFile {
		app.notices.Notify("m shows a Markdown file rendered: show one first")
		return
	}
	if app.browsing() {
		app.browser.markdownSource = !app.browser.markdownSource
	} else {
		app.reviewRendered = !app.reviewRendered
	}
	app.syncMarkdown()
}

// syncMarkdown shows the document in the code view's place while a
// Markdown file shows rendered, and the code view otherwise. Browsing,
// files show rendered until m; in a review, their diffs, until m.
func (app *app) syncMarkdown() {
	file := app.view.File()
	rendering := app.reviewRendered
	if app.browsing() {
		rendering = !app.browser.markdownSource
	}
	wanted := rendering && file != nil && isMarkdown(file.Diff.Path()) && file.Diff.Status != diff.DeletedFile
	shown := app.rendered
	if wanted {
		if shown == nil {
			shown = &renderedMarkdown{document: document.New(app.markdownZoom.Kit())}
			shown.document.OnLink = func(target string) { app.openLink(shown.path, target) }
			shown.document.Style = app.markdownStyle
			app.rendered = shown
		}
		var lines []string
		for _, line := range file.Diff.Lines {
			if line.Kind != diff.Removed { // the file after the change
				lines = append(lines, line.Text)
			}
		}
		text := strings.Join(lines, "\n")
		if shown.path != file.Diff.Path() || shown.document.Source() != text {
			if shown.path != file.Diff.Path() {
				shown.document.SetText("") // another file starts at its top
			}
			shown.path = file.Diff.Path()
			shown.document.SetText(text)
		}
	}
	if shown == nil || shown.on == wanted {
		return
	}
	shown.on = wanted
	if wanted {
		app.swapRight(app.view, shown.document)
	} else {
		app.swapRight(shown.document, app.view)
	}
}

// swapRight puts one widget in another's place in the right column.
func (app *app) swapRight(out widget.PreferredSizeLocateableWidget, in widget.PreferredSizeLocateableWidget) {
	children := app.right.Children()
	replaced := make([]widget.PreferredSizeLocateableWidget, len(children))
	for index, child := range children {
		replaced[index] = child
		if child == out {
			replaced[index] = in
		}
	}
	app.right.RemoveChildren()
	app.right.AddChild(replaced...)
}

// markdownKeys are the keys while a Markdown file shows rendered: the
// document scrolls by the keys that scroll code, and the others go to
// the code view, which isn't on show to read them.
func (app *app) markdownKeys(typing bool) {
	shown := app.rendered
	if shown == nil || !shown.on || typing {
		return
	}
	line := int(20 * app.scale)
	page := max(line, shown.document.GetWidget().Rect.Dy()*9/10)
	switch {
	case repeatingKey(ebiten.KeyJ), repeatingKey(ebiten.KeyArrowDown):
		shown.document.ScrollBy(2 * line)
	case repeatingKey(ebiten.KeyK), repeatingKey(ebiten.KeyArrowUp):
		shown.document.ScrollBy(-2 * line)
	case repeatingKey(ebiten.KeyPageDown):
		shown.document.ScrollBy(page)
	case repeatingKey(ebiten.KeyPageUp):
		shown.document.ScrollBy(-page)
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		shown.document.ScrollBy(-shown.document.Offset())
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		shown.document.ScrollBy(1 << 30)
	default:
		app.view.Keys()
	}
}

// repeatingKey says a key was pressed this tick, or is held long enough
// to repeat.
func repeatingKey(key ebiten.Key) bool {
	held := inpututil.KeyPressDuration(key)
	return held == 1 || (held >= 20 && held%3 == 0)
}

// lineSuffix is ":12" after a path, as code is cited.
var lineSuffix = regexp.MustCompile(`:(\d+)$`)

// lineFragment is "#L12" after a path, as a forge links a line.
var lineFragment = regexp.MustCompile(`^L(\d+)`)

// errOutside is a link out of the repository.
var errOutside = errors.New("outside the repository")

// linkTarget is the file and line a link names, from the file it is in
// ("" for the top), or the address of one that goes elsewhere.
func linkTarget(from string, target string) (string, int, string, error) {
	target = strings.TrimSpace(target)
	if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
		return "", 0, target, nil
	}
	if strings.HasPrefix(target, "#") {
		return "", 0, "", errors.New("a section of the page: not followed")
	}
	line := 0
	if place, fragment, ok := strings.Cut(target, "#"); ok {
		target = place
		if match := lineFragment.FindStringSubmatch(fragment); match != nil {
			line, _ = strconv.Atoi(match[1])
		}
	}
	if match := lineSuffix.FindStringSubmatch(target); match != nil {
		line, _ = strconv.Atoi(match[1])
		target = strings.TrimSuffix(target, match[0])
	}
	if unescaped, err := url.PathUnescape(target); err == nil {
		target = unescaped
	}
	if target == "" {
		return "", 0, "", errors.New("an empty link")
	}
	if strings.HasPrefix(target, "/") {
		target = strings.TrimPrefix(target, "/")
	} else if from != "" {
		target = path.Join(path.Dir(from), target)
	}
	target = path.Clean(target)
	if target == ".." || strings.HasPrefix(target, "../") {
		return "", 0, "", errOutside
	}
	return target, line, "", nil
}

// openLink opens what a link in a document names: a file of the
// repository, at its line. One that goes elsewhere is said, not opened.
func (app *app) openLink(from string, target string) {
	file, line, address, err := linkTarget(from, target)
	switch {
	case err != nil:
		app.notices.Notify("Not opened: " + target + ": " + err.Error())
	case address != "":
		app.notices.Notify("A link out of the repository, not opened: " + address)
	default:
		app.jump(navigate.Location{Path: file, Line: max(1, line)})
	}
}
