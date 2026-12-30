package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestZoomsFile(t *testing.T) {
	assert.Empty(t, ZoomsPath(""), "no user folder: nothing kept")
	path := ZoomsPath(t.TempDir())
	assert.Equal(t, filepath.Join("grasp", "zoom.json"), filepath.Join(filepath.Base(filepath.Dir(path)), filepath.Base(path)))

	tests := []struct {
		name    string
		content string
		want    Zooms
		problem string
	}{
		{"no file: none", "", Zooms{}, ""},
		{"kept", `{"code": 1.2, "list": 0.9}`, Zooms{"code": 1.2, "list": 0.9}, ""},
		{"unreadable: none, and said", `{"code": `, Zooms{}, "reading the text zooms in"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := ZoomsPath(t.TempDir())
			if test.content != "" {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, []byte(test.content), 0o644))
			}
			zooms, err := ReadZooms(path)
			assert.Equal(t, test.want, zooms)
			if test.problem == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, test.problem)
			}
		})
	}

	t.Run("written and read again, the folder made", func(t *testing.T) {
		path := ZoomsPath(t.TempDir())
		written := Zooms{"code": 1.3, "panel": 0.8, "markdown": 1}
		require.NoError(t, WriteZooms(path, written))
		zooms, err := ReadZooms(path)
		require.NoError(t, err)
		assert.Equal(t, written, zooms)
	})
}
