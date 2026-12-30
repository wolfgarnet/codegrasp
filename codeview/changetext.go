package codeview

import (
	"strings"

	"github.com/wolfgarnet/pixframe/diff"
)

// ChangeText is the code of a change, for copying when nothing is selected:
// its new lines, or its old lines when it only removes.
func ChangeText(lines []diff.Line, first int, last int) string {
	var added, removed []string
	for _, line := range lines[first : last+1] {
		if line.Kind == diff.Added {
			added = append(added, line.Text)
		} else {
			removed = append(removed, line.Text)
		}
	}
	if len(added) > 0 {
		return strings.Join(added, "\n")
	}
	return strings.Join(removed, "\n")
}
