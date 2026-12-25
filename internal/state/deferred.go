package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
)

// Deferred is an incoming change that was not yet written to the folder because the
// file was open or changed locally (architecture 6.3). HEAD and the index already carry
// the new version; the file in the folder still has the content Old (a blob id, "" if
// the file did not exist).
type Deferred struct {
	Path string `json:"path"`
	Old  string `json:"old"`
}

const deferredFile = "deferred.json"

// LoadDeferred reads the deferred updates; a missing file means none.
func LoadDeferred(dir string) ([]Deferred, error) {
	b, err := os.ReadFile(filepath.Join(dir, deferredFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d []Deferred
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	return d, nil
}

// SaveDeferred writes the deferred updates atomically; an empty list removes the file.
func SaveDeferred(dir string, d []Deferred) error {
	p := filepath.Join(dir, deferredFile)
	if len(d) == 0 {
		err := os.Remove(p)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	sort.Slice(d, func(i, j int) bool { return d[i].Path < d[j].Path })
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
