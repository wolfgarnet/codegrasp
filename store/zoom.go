package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wolfgarnet/pixframe/atomicfile"
)

// Zooms are each kind of pane's text zoom, "code", "list", "panel" and
// "markdown", as factors of the text size set: state kept for the user,
// not a setting, so the settings files stay as written.
type Zooms map[string]float64

// ZoomsPath is where the zooms live, in the user's folder of grasp's
// under userConfig; "" for no folder, so nothing is kept.
func ZoomsPath(userConfig string) string {
	if userConfig == "" {
		return ""
	}
	return filepath.Join(userConfig, "grasp", "zoom.json")
}

// ReadZooms reads the zooms. A missing file is none.
func ReadZooms(path string) (Zooms, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Zooms{}, nil
	}
	if err != nil {
		return Zooms{}, fmt.Errorf("reading the text zooms: %w", err)
	}
	zooms := Zooms{}
	if err := json.Unmarshal(data, &zooms); err != nil {
		return Zooms{}, fmt.Errorf("reading the text zooms in %s: %w", path, err)
	}
	return zooms, nil
}

// WriteZooms saves the zooms, whole or not at all, making the folder.
func WriteZooms(path string, zooms Zooms) error {
	data, err := json.MarshalIndent(zooms, "", "\t")
	if err != nil {
		return fmt.Errorf("saving the text zooms: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("saving the text zooms: %w", err)
	}
	if err := atomicfile.Write(path, data, 0o644); err != nil {
		return fmt.Errorf("saving the text zooms: %w", err)
	}
	return nil
}
