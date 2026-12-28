package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/codegrasp/codeview"
)

// panelPlaces are the references panel's lines, colours left out.
func panelPlaces(application *app) []string {
	var places []string
	for _, entry := range application.navigator.list.Entries() {
		places = append(places, stripColour(application.referenceLabel(entry.(*referenceRow))))
	}
	return places
}

// waitForCalls polls until the call graph is built and its question
// answered.
func waitForCalls(t *testing.T, application *app) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for application.navigator.callsResults != nil {
		require.True(t, time.Now().Before(deadline), "the call graph was not built")
		application.pollCalls()
		time.Sleep(5 * time.Millisecond)
	}
}

func TestCallersWaitForTheCallGraph(t *testing.T) {
	application := moduleApp(t)
	application.newNavigatorPanel(application.face)
	helper := codeview.Request{Path: "helper.go", Line: 4, Column: 6}

	application.showUsage(usageCallers, helper)
	assert.Contains(t, application.notices.Notice(), "Working out the module's calls")
	assert.False(t, application.navigator.panelOpen)
	waitForCalls(t, application)
	require.True(t, application.navigator.panelOpen, "the question waiting is answered")
	assert.Equal(t, "1 caller of helper — Escape closes", application.navigator.panelTitle.Label)
	assert.Equal(t, []string{"main.go  1", "      4  main  ·  println(helper())"}, panelPlaces(application))

	application.showUsage(usageCallees, codeview.Request{Path: "main.go", Line: 3, Column: 5})
	assert.Nil(t, application.navigator.callsResults, "built once per index")
	assert.Equal(t, []string{"helper.go  1", "      4  helper  ·  func helper() int {"}, panelPlaces(application))
	assert.Contains(t, application.navigator.panelTitle.Label, "main calls 1 function —")

	application.showUsage(usageCallers, codeview.Request{Path: "main.go", Line: 1, Column: 0})
	assert.Contains(t, application.notices.Notice(), "No Go function there")
}

func TestImplementationsNone(t *testing.T) {
	application := moduleApp(t)
	application.newNavigatorPanel(application.face)
	application.showUsage(usageImplementations, codeview.Request{Path: "helper.go", Line: 4, Column: 6})
	assert.Contains(t, application.notices.Notice(), "No Go type or method there")
}

func TestUsageWaitsForTheIndex(t *testing.T) {
	application := moduleApp(t)
	application.navigator.index = nil
	application.showUsage(usageCallers, codeview.Request{Path: "helper.go", Line: 4, Column: 6})
	assert.Contains(t, application.notices.Notice(), "Still indexing")
}
