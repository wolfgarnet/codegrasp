package github

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommitPulls(t *testing.T) {
	client, log := fakeGH(t, t.TempDir(), `[{"number": 12, "title": "Keep notes", "body": "Why: notes got lost.", "state": "closed"}]`)
	pulls, err := client.CommitPulls("abc123")
	require.NoError(t, err)
	assert.Equal(t, []CommitPull{{Number: 12, Title: "Keep notes", Body: "Why: notes got lost."}}, pulls)
	called, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, "api repos/{owner}/{repo}/commits/abc123/pulls\n", string(called))

	client, _ = fakeGH(t, t.TempDir(), "not json")
	_, err = client.CommitPulls("abc123")
	assert.Error(t, err)
}
