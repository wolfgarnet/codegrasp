package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The usage and the help name the command as it is now, and nothing by
// the tool's old name.
func TestNamedGrasp(t *testing.T) {
	assert.Contains(t, usage, "usage: grasp ")
	assert.NotContains(t, usage, "goreview")
	for _, section := range keySections {
		for _, key := range section.Keys {
			assert.NotContains(t, key.Does, "goreview", key.Key)
		}
	}
}
