package index

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Save writes the index as indented JSON. It writes a temporary file next
// to path and renames it, so a crash never leaves a half-written index.
func Save(path string, x *Index) error {
	data, err := json.MarshalIndent(x, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".pixeltwin-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Load reads and validates an index written by Save.
func Load(path string) (*Index, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the user names the index file
	if err != nil {
		return nil, err
	}
	var x Index
	if err := json.Unmarshal(data, &x); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if x.Version != Version {
		return nil, fmt.Errorf("%s: index version %d, want %d (rebuild it with pixeltwin index)", path, x.Version, Version)
	}
	if err := x.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &x, nil
}
