package main

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The tool's old name is left only in the places its data are kept,
// until they move.
var oldPlaces = regexp.MustCompile(`\.git/goreview|\.goreview`)

func TestNamedGrasp(t *testing.T) {
	assert.Contains(t, usage, "usage: grasp ")
	assert.NotContains(t, usage, "goreview")
	for _, section := range keySections {
		for _, key := range section.Keys {
			assert.NotContains(t, oldPlaces.ReplaceAllString(key.Does, ""), "goreview", key.Key)
		}
	}
}
