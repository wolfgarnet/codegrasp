package ask

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithEnvironment(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	t.Setenv("GRASP_TEST_NAME", "work")
	agent := Claude.WithEnvironment(map[string]string{
		"CLAUDE_CONFIG_DIR": "~/.claude-$GRASP_TEST_NAME",
		"A":                 "plain",
	})
	assert.Equal(t, []string{"A=plain", "CLAUDE_CONFIG_DIR=" + home + "/.claude-work"}, agent.Environment)
	assert.Nil(t, Claude.Environment, "the profile itself unchanged")
	assert.Nil(t, Claude.WithEnvironment(nil).Environment)
}

func TestRunSetsTheEnvironment(t *testing.T) {
	agent := Custom([]string{"sh", "-c", "echo $GRASP_TEST_ACCOUNT"}).WithEnvironment(map[string]string{"GRASP_TEST_ACCOUNT": "work"})
	var answer strings.Builder
	for event := range Run(context.Background(), agent, t.TempDir(), "", "") {
		answer.WriteString(event.Text)
		assert.Empty(t, event.Error)
	}
	assert.Equal(t, "work\n", answer.String())
}
