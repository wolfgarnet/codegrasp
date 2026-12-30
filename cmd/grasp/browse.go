package main

import (
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"

	files "github.com/wolfgarnet/pixframe/code/browser"
	"github.com/wolfgarnet/pixframe/tree"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/codegrasp/browse"
	"github.com/wolfgarnet/codegrasp/codeview"
	"github.com/wolfgarnet/codegrasp/navigate"
	"github.com/wolfgarnet/codegrasp/review"
	"github.com/wolfgarnet/codegrasp/session"
)

// browser shows the repository to read it: its files as a tree in the
// left pane, a file whole in the code view. It keeps its place while the
// review is on show, and the review keeps its own meanwhile.
type browser struct {
	on bool
	// markdownSource shows Markdown files as their source, not rendered:
	// m switches.
	markdownSource bool
	// top is the repository's top folder; revision the commit browsed, ""
	// for the working tree.
	top      string
	revision string
	// label names the revision as given, "" for its short hash.
	label string
	// tree shows the files; it is the app's, one for every revision.
	tree *files.Files
	// generated are the files a tool made, as the review marks them.
	generated map[string]bool
	heading   *widget.Text
	// headingRow holds the heading; placeholder stands where the commit
	// picker is in a review.
	headingRow  *widget.Container
	placeholder *widgets.FixedHeight
	// history is on show in place of the tree, nil for the tree; marks
	// likewise.
	history *browseHistory
	marks   *marksPane
	outline *outlinePane
	// requests are the change requests on show in place of the tree.
	requests *requestsPane
	// filter is the tag whose files alone the tree shows, "" for all;
	// all are the files meanwhile, and unfiltered how the tree was.
	filter     string
	all        files.List
	unfiltered tree.State
	// commits are the commits' changes loaded from the history, by hash;
	// commitOf says which commit a loaded change is.
	commits  map[string]*review.Review
	commitOf map[*review.Review]browse.Commit
	// commitBanner shows the message of the commit on show above the code.
	commitBanner   *widget.Container
	commitText     *widget.Text
	commitBannerOn bool
	// blameOn shows who changed each line beside the files browsed;
	// blames are those read, by path, blameReading those being read, and
	// blameResults delivers them.
	blameOn      bool
	blames       map[string]*fileBlame
	blameReading map[string]bool
	blameResults chan blameRead
	// hovered is the blame's commit under the mouse, its message above
	// the code; messages are the commits' bodies read, by hash.
	hovered  *browse.Commit
	messages map[string]string
	// review is the review left for browsing, put back on return; groups
	// says its group header was on show.
	review *review.Review
	groups bool
	// sources are the files read, so going back to one doesn't read it
	// again.
	sources map[string]*review.File
	// shown is the path of the file on show.
	shown string
	// places are browse's back and forward while the review is on show;
	// reviewHistory and reviewPlace the review's while browsing.
	places        codeview.History
	reviewHistory codeview.History
	reviewPlace   codeview.Place
}

// browsing says whether the repository is browsed, not reviewed.
func (app *app) browsing() bool {
	return app.browser != nil && app.browser.on
}

// toggleBrowse is B: from the review, browse what is reviewed at the file
// and line on show; from browsing, back to the review as it was left.
func (app *app) toggleBrowse() {
	if app.browsing() {
		app.stopBrowse()
		return
	}
	path, line := app.shownPathLine()
	app.startBrowse(app.reviewedRevision(), path, line)
}

// reviewedRevision is the commit the review shows the code at: the
// commit picked, or the range's last; "" for the working tree, when the
// review holds uncommitted changes.
func (app *app) reviewedRevision() string {
	var commitRange session.Range
	if app.picker != nil {
		switch key := app.picker.entryHash(); key {
		case "", sinceKey:
		case uncommittedKey:
			return ""
		default:
			return key
		}
		commitRange = app.picker.commitRange
	}
	arguments := app.loader.Arguments
	if len(arguments) == 1 && strings.HasSuffix(arguments[0], "^!") {
		return strings.TrimSuffix(arguments[0], "^!")
	}
	if commitRange.Uncommitted || len(commitRange.Commits) == 0 {
		return ""
	}
	return commitRange.Commits[len(commitRange.Commits)-1].Hash
}

// shownPathLine is the file on show and the line at the top of the view;
// "" when nothing is shown.
func (app *app) shownPathLine() (string, int) {
	file := app.view.File()
	if file == nil {
		return "", 0
	}
	return file.Diff.NewPath, app.view.TopLine()
}

// startBrowse browses revision ("" for the working tree), at path and
// line when the tree holds it.
func (app *app) startBrowse(revision string, path string, line int) bool {
	if app.browser == nil || app.browser.revision != revision {
		made, err := app.newBrowser(revision)
		if err != nil {
			app.notices.SetProblem("Browsing failed: " + err.Error())
			return false
		}
		app.browser = made
	}
	browser := app.browser
	browser.on = true
	browser.review = app.view.Review()
	browser.reviewPlace = app.view.Place()
	browser.reviewHistory = app.navigator.history
	app.navigator.history = browser.places
	app.view.Browsing = true
	app.view.SourceTag = browser.name()
	app.view.SetScope("") // the review's commit picked is not what is browsed
	browser.groups = app.grouper != nil && app.grouper.shown
	if browser.groups {
		app.banner.RemoveChild(app.grouper.header) // the review's group, not what is browsed
		app.grouper.shown = false
	}
	app.placeBrowsePane()
	switch {
	case path != "" && browser.tree.Has(path):
		app.browseFile(path, line, false)
	case browser.shown != "":
		app.browseFile(browser.shown, 0, false)
	default:
		if first := browser.tree.First(); first != "" {
			app.browseFile(first, 0, false)
		}
	}
	app.showBack()
	app.applyChoice()
	app.notices.Notify("Browsing " + browser.name() + " · B returns to the review")
	return true
}

// stopBrowse returns to the review as it was left.
func (app *app) stopBrowse() {
	browser := app.browser
	browser.on = false
	browser.tree.Leave()
	browser.places = app.navigator.history
	app.navigator.history = browser.reviewHistory
	app.view.Browsing = false
	app.view.SourceTag = ""
	app.syncCommitBanner()
	if browser.groups {
		app.banner.AddChild(app.grouper.header)
		app.grouper.shown = true
	}
	app.setRange(app.picker.commitRange)
	if app.view.Review() != browser.review || len(browser.review.Files) == 0 {
		app.view.SetReview(browser.review) // a commit's change was on show
	}
	if len(browser.review.Files) > 0 {
		app.view.Restore(browser.reviewPlace)
	}
	app.showBack()
	app.applyChoice() // the title
}

// newBrowser reads the repository's files at revision.
func (app *app) newBrowser(revision string) (*browser, error) {
	top, err := browse.Top(app.loader.Directory)
	if err != nil {
		return nil, err
	}
	paths, err := browse.Files(top, revision)
	if err != nil {
		return nil, err
	}
	browser := &browser{
		top:       top,
		revision:  revision,
		tree:      app.files,
		generated: session.GeneratedByName(top, paths, app.settings.Generated),
		sources:   map[string]*review.File{},
		commits:   map[string]*review.Review{},
		commitOf:  map[*review.Review]browse.Commit{},
		blames:    map[string]*fileBlame{},
		messages:  map[string]string{},
		// Each file is read at most once at a time: room for a few.
		blameReading: map[string]bool{},
		blameResults: make(chan blameRead, 16),
	}
	browser.placeholder = &widgets.FixedHeight{Container: widget.NewContainer()}
	browser.heading = widget.NewText(
		widget.TextOpts.Text("", app.leftFace(), app.theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * app.scale), Top: int(4 * app.scale), Bottom: int(4 * app.scale)}),
	)
	browser.newHeadingRow(app)
	app.newCommitBanner(browser)
	// Another revision's files begin folded.
	browser.tree.SetFiles(files.List{})
	browser.tree.SetFiles(browser.listed(paths))
	return browser, nil
}

// name says what is browsed: the working tree, or a commit by its short
// hash.
func (browser *browser) name() string {
	switch {
	case browser.revision == "":
		return "working tree"
	case browser.label != "":
		return browser.label
	}
	return shortCommit(browser.revision)
}

// newHeadingRow makes the line over the tree: what is browsed, and the
// keys.
func (browser *browser) newHeadingRow(app *app) {
	row := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(app.theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false}),
		)),
	)
	row.AddChild(browser.heading)
	browser.headingRow = row
}

// newFiles makes the tree of files browsed.
func (app *app) newFiles() {
	app.files = files.NewFiles(app.leftKit())
	app.files.Tree.PressOpens = true
	// The keys are the code view's.
	app.files.Tree.Keys = func() bool { return false }
	app.files.Tree.Register(app.window)
	app.files.OnPick = func(pick files.Pick) {
		if !pick.Folder && pick.Path != app.browser.shown {
			app.browseFile(pick.Path, 0, true)
		}
	}
	app.leftZoom.Part(app.files.Tree)
}

// listed are paths as files of the tree, the generated ones marked.
func (browser *browser) listed(paths []string) files.List {
	var list files.List
	for _, path := range paths {
		file := files.File{Path: path}
		if browser.generated[path] {
			file.Note = "generated"
		}
		list.Files = append(list.Files, file)
	}
	return list
}

// browseFile shows a file of the tree whole, line at the top when above
// 0. A click from the tree, as a jump, can be gone back from.
func (app *app) browseFile(path string, line int, remember bool) bool {
	browser := app.browser
	file, err := app.browseSource(path)
	if err != nil {
		app.notices.Notify("Cannot open " + path + ": " + err.Error())
		return false
	}
	if remember && app.view.File() != nil {
		app.pushPlace(app.view.Place())
	}
	browser.shown = path
	if line > 0 {
		app.view.ShowSourceTop(file, line)
	} else {
		app.view.ShowSource(file)
	}
	browser.tree.Show(path)
	return true
}

// browseSource reads a file at the revision browsed, once.
func (app *app) browseSource(path string) (*review.File, error) {
	browser := app.browser
	if file, ok := browser.sources[path]; ok {
		return file, nil
	}
	content, err := browse.Read(browser.top, browser.revision, path)
	if err != nil {
		return nil, err
	}
	file := review.Source(path, content)
	if browser.generated[path] {
		file.Generated = "generated"
	}
	app.placeNotesOn(file)
	browser.sources[path] = file
	return file, nil
}

// browseJump is a jump while browsing: Go navigation and the command
// line land in the tree's files, not the review's.
func (app *app) browseJump(location navigate.Location) bool {
	file, err := app.browseSource(location.Path)
	if err != nil {
		app.notices.Notify("Cannot open " + location.Path + ": " + err.Error())
		return false
	}
	app.pushPlace(app.view.Place())
	app.browser.shown = location.Path
	app.view.ShowSourceLine(file, location.Line, location.Column, location.Length)
	app.browser.tree.Show(location.Path)
	return true
}
