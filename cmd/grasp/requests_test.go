package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/codegrasp/ask"
	"github.com/wolfgarnet/codegrasp/requests"
)

// requestsApp is readingApp with requests kept in a folder of the test's.
func requestsApp(t *testing.T) (*app, string) {
	t.Helper()
	application, repository, _ := readingApp(t)
	application.requestsDirectory = filepath.Join(t.TempDir(), "requests")
	application.requestTop = repository
	command := exec.Command("git", "config", "user.name", "Ada")
	command.Dir = repository
	require.NoError(t, command.Run())
	return application, repository
}

// requestLabels are the requests list's lines, colours left out.
func requestLabels(application *app) []string {
	var labels []string
	for _, entry := range application.browser.requests.list.Entries() {
		labels = append(labels, stripColour(application.requestLabel(entry.(*requestRow))))
	}
	return labels
}

// writeRequest writes a request on func Check, lines 3–6, through the
// menu and the editor.
func writeRequest(t *testing.T, application *app, text string) requests.Request {
	t.Helper()
	menuItem(t, application, 3, "Change request on").Action()
	require.True(t, application.editor.isOpen())
	assert.Contains(t, application.editor.label.Label, "Change request on func Check")
	assert.Same(t, application.editor.requestInput, application.editor.input, "it says what a request holds, not \"Write a note\"")
	application.finishNote(text, true)
	found, problems := requests.List(application.requestsDirectory)
	require.Empty(t, problems)
	require.NotEmpty(t, found)
	return found[0]
}

func TestRequestIsWrittenFromTheMenu(t *testing.T) {
	application, _ := requestsApp(t)
	request := writeRequest(t, application, "Reject short tokens\n\nThey are guesses.\nKeep: the signature\nDone when: a test with \"ab\" fails")
	assert.Contains(t, application.notices.Notice(), "Saved the change request")
	assert.Equal(t, "Reject short tokens", request.Title)
	assert.Equal(t, requests.Open, request.Status)
	assert.Equal(t, "Ada", request.Author, "git's user")
	assert.Equal(t, "repository", request.Repository)
	assert.NotEmpty(t, request.Revision)
	assert.Equal(t, []string{"the signature"}, request.Constraints)
	assert.Equal(t, []string{`a test with "ab" fails`}, request.Acceptance)
	require.Len(t, request.Targets, 1)
	target := request.Targets[0]
	assert.Equal(t, "check.go", target.Path)
	assert.Equal(t, 3, target.First)
	assert.Equal(t, 6, target.Last)
	assert.Equal(t, "Check", target.Symbol)
	assert.Equal(t, "go", target.Language)
	assert.Contains(t, target.Text, "func Check(token string) bool {")

	application.openRequestEditor(application.view.File(), request, "", "x")
	application.finishNote("  ", true)
	assert.Equal(t, "No change request written", application.notices.Notice())

	markCheck(t, application, "#auth")
	assert.Same(t, application.editor.noteInput, application.editor.input, "a note's editor again")
}

func TestRequestsListFollowsTheirTargets(t *testing.T) {
	application, repository := requestsApp(t)
	writeRequest(t, application, "Reject short tokens")
	application.toggleRequests()
	require.True(t, application.requestsOpen())
	assert.Equal(t, application.browser.requests.list, application.left.Children()[2], "in place of the tree")
	day := time.Now().Format("2006-01-02")
	assert.Equal(t, []string{"Open (1)", "  Reject short tokens · " + day, "      check.go:3 Check"}, requestLabels(application))

	write(t, repository, "check.go", "// Package shapes.\n"+tokenSource)
	rereadBrowsed(application)
	application.listRequests()
	assert.Equal(t, "      check.go:4 Check (moved)", requestLabels(application)[2])

	write(t, repository, "check.go", strings.Replace(tokenSource, `token != ""`, `len(token) > 2`, 1))
	rereadBrowsed(application)
	application.listRequests()
	assert.Equal(t, "      check.go:3 Check (changed)", requestLabels(application)[2])

	application.pickRequest(application.browser.requests.list.Entries()[1].(*requestRow))
	require.True(t, application.requestPanelOpen())
	assert.Contains(t, application.requester.title.Label, "Change request · open")
	application.setRequestStatus(requests.Done)
	assert.Equal(t, "Done (1)", requestLabels(application)[0])
	application.setRequestStatus(requests.Open)

	application.toggleRequests()
	assert.False(t, application.requestsOpen())
}

// draftAgent drafts a request whatever it is asked.
var draftAgent = ask.Agent{Name: "drafter", Arguments: func(string) []string {
	return []string{"sh", "-c", `cat > /dev/null; printf 'Title: Reject short tokens\n\nThey are guesses.\nKeep: the signature\n'`}
}}

func TestRequestDraftedFromAConversation(t *testing.T) {
	application, _ := requestsApp(t)
	application.asker.agent = draftAgent
	menuItem(t, application, 3, "Improve").Action()
	waitForAnswer(t, application)
	application.draftRequest()
	waitForAnswer(t, application)
	require.True(t, application.editor.isOpen(), "the draft opens in the editor, to edit")
	assert.Equal(t, "Title: Reject short tokens\n\nThey are guesses.\nKeep: the signature", application.editor.input.GetText())
	application.finishNote(application.editor.input.GetText(), true)

	found, _ := requests.List(application.requestsDirectory)
	require.Len(t, found, 1)
	assert.Equal(t, "Reject short tokens", found[0].Title)
	assert.Equal(t, []string{"the signature"}, found[0].Constraints)
	assert.Equal(t, "Check", found[0].Targets[0].Symbol)
	assert.Contains(t, found[0].Context, "The answer it came from", "with the improve answer")
}

func TestRequestDraftNeedsCodeRead(t *testing.T) {
	application := askApp(t, echoAgent)
	application.startAsk(application.view.Review().Files[0], 0, "")
	application.draftRequest()
	assert.Contains(t, application.notices.Notice(), "Change requests are on code read")
	assert.False(t, application.asker.running)
}

func TestRequestSentToTheReadersAgent(t *testing.T) {
	application, _ := requestsApp(t)
	request := writeRequest(t, application, "Reject short tokens")
	application.showRequest(request)

	application.sendRequest()
	assert.Contains(t, application.notices.Notice(), "Set requests.command", "none by default")
	assert.False(t, application.requestRunning())

	received := filepath.Join(t.TempDir(), "received")
	application.requestCommand = []string{"sh", "-c", "cat > " + received + "; pwd; echo edited check.go"}
	application.sendRequest()
	require.True(t, application.requestRunning())
	deadline := time.Now().Add(10 * time.Second)
	for application.requestRunning() {
		require.True(t, time.Now().Before(deadline), "the agent did not finish")
		application.pollRequest()
		time.Sleep(5 * time.Millisecond)
	}
	assert.Contains(t, application.requester.output.String(), "edited check.go")
	assert.Contains(t, application.requester.output.String(), application.requestTop, "run in the repository")
	assert.Contains(t, application.notices.Notice(), "The agent is done")
	sent, err := os.ReadFile(received)
	require.NoError(t, err)
	assert.Contains(t, string(sent), "Carry out the change request below")
	assert.Contains(t, string(sent), "# Change request: Reject short tokens")
}
