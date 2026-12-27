package browse

import (
	"fmt"
	"sort"
)

// LineHistory are the commits that last changed lines first to last of a
// file (1-based), newest first, at most most of them, each with its whole
// message. Lines not committed yet are left out.
func LineHistory(top string, revision string, path string, first int, last int, most int) ([]Commit, error) {
	blame, err := ReadBlame(top, revision, path)
	if err != nil {
		return nil, fmt.Errorf("reading the history of %s: %w", path, err)
	}
	seen := map[string]bool{}
	var commits []Commit
	for line := first; line <= last; line++ {
		blamed, ok := blame.Lines[line]
		if !ok || blamed.Hash == NotCommitted || seen[blamed.Hash] {
			continue
		}
		seen[blamed.Hash] = true
		commits = append(commits, blame.Commits[blamed.Hash])
	}
	sort.SliceStable(commits, func(one int, other int) bool { return commits[one].When.After(commits[other].When) })
	if len(commits) > most {
		commits = commits[:most]
	}
	for index := range commits {
		if body, err := Message(top, commits[index].Hash); err == nil {
			commits[index].Body = body
		}
	}
	return commits, nil
}
