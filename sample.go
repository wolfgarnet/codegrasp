// Package grasp holds what the tool takes from the repository's root:
// the sample settings, whose comments describe each setting.
package codegrasp

import _ "embed"

// Sample is grasp.sample.yaml: every setting, its default and a comment.
//
//go:embed grasp.sample.yaml
var Sample []byte
