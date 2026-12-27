package github

import (
	"encoding/json"
	"fmt"
)

// CommitPull is a pull request a commit came in by: enough to say why
// the commit was made.
type CommitPull struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

// CommitPulls are the pull requests that hold a commit, through the
// repository's own GitHub remote.
func (client Client) CommitPulls(hash string) ([]CommitPull, error) {
	output, err := client.run("api", "repos/{owner}/{repo}/commits/"+hash+"/pulls")
	if err != nil {
		return nil, err
	}
	var pulls []CommitPull
	if err := json.Unmarshal(output, &pulls); err != nil {
		return nil, fmt.Errorf("reading the pull requests of %s: %w", hash, err)
	}
	return pulls, nil
}
