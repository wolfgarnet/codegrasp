package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLayers(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	output, err := exec.Command("git", "-C", repository, "init", "-q").CombinedOutput()
	require.NoError(t, err, string(output))
	root, err := filepath.EvalSymlinks(repository)
	require.NoError(t, err)

	layers, err := Layers(filepath.Join(repository))
	require.NoError(t, err)
	require.Len(t, layers, 3)
	assert.Equal(t, "user", layers[0].Name)
	assert.Equal(t, Layer{Name: "repository", Base: filepath.Join(root, ".grasp")}, layers[1])
	assert.Equal(t, Layer{Name: "private", Base: filepath.Join(root, ".git", "grasp", "config")}, layers[2])
}

// A repository's file under the tool's old name is read while it is the
// only one, and the layer says what to rename it.
func TestRepositoryLayerOldName(t *testing.T) {
	tests := []struct {
		name    string
		files   []string
		base    string
		renamed string
	}{
		{"none", nil, ".grasp", ""},
		{"the new", []string{".grasp.yaml"}, ".grasp", ""},
		{"the old alone", []string{".goreview.yml"}, ".goreview", ".grasp"},
		{"both, the new wins", []string{".grasp.yaml", ".goreview.yaml"}, ".grasp", ""},
		{"two old files clash", []string{".goreview.yaml", ".goreview.yml"}, ".goreview", ".grasp"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range test.files {
				require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte("context:\n  lines: 2\n"), 0o644))
			}
			layer := repositoryLayer(root)
			assert.Equal(t, filepath.Join(root, test.base), layer.Base)
			if test.renamed == "" {
				assert.Empty(t, layer.Renamed)
				return
			}
			assert.Equal(t, filepath.Join(root, test.renamed), layer.Renamed)
			read := layer.Read()
			if len(test.files) == 2 {
				require.Error(t, read.Err, "said, not ignored")
				assert.Contains(t, read.Err.Error(), "keep one")
				return
			}
			require.NoError(t, read.Err)
			assert.Equal(t, "2", read.Values["context.lines"], "its settings read")
		})
	}
}

func TestLayerRead(t *testing.T) {
	directory := t.TempDir()
	base := filepath.Join(directory, "config")
	tests := []struct {
		name   string
		files  map[string]string
		values map[string]string
		fails  string
	}{
		{"no file", nil, nil, ""},
		{"some settings", map[string]string{"config.yaml": "context:\n  lines: 8\nai:\n  agent: codex\n  environment: {A: b}\n"},
			map[string]string{"context.lines": "8", "ai.agent": "codex", "ai.environment": `{"A":"b"}`}, ""},
		{"a section alone sets nothing", map[string]string{"config.yml": "context:\n"}, map[string]string{}, ""},
		{"a misspelt key", map[string]string{"config.yaml": "contxt:\n  lines: 8\n"}, map[string]string{}, "contxt"},
		{"both extensions", map[string]string{"config.yaml": "", "config.yml": ""}, nil, "keep one"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, name := range []string{"config.yaml", "config.yml"} {
				_ = os.Remove(filepath.Join(directory, name))
			}
			for name, text := range test.files {
				require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte(text), 0o644))
			}
			read := Layer{Name: "user", Base: base}.Read()
			if test.fails != "" {
				require.Error(t, read.Err)
				assert.Contains(t, read.Err.Error(), test.fails)
				return
			}
			require.NoError(t, read.Err)
			assert.Equal(t, test.values, read.Values)
			if test.files != nil {
				assert.NotEmpty(t, read.File)
			}
		})
	}
}
