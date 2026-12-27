package ask

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReadingPrompt(t *testing.T) {
	context := Context{Reading: true, Subject: "func Check in check.go", Callers: "use.go:3 in Use: Check(x)\n", Callees: "strings.Cut (strings.go:1)\n",
		History: "- abc 2026-01-01 Ada: Add check\n", Notes: "#auth guards tokens\n"}
	prompt := FirstPrompt(context, "Why?")
	assert.Contains(t, prompt, "read and understand")
	assert.NotContains(t, prompt, "review")
	for _, part := range []string{"Where it is called from:\nuse.go:3", "What it calls:\nstrings.Cut", "newest first", "reader's notes", "```mermaid"} {
		assert.Contains(t, prompt, part)
	}
	assert.Contains(t, FirstPrompt(Context{Subject: "a change"}, "Why?"), "review", "reviews keep their wording")
}
