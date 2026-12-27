package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Kept is a file that was changed on one side and deleted on the other. The change won
// (architecture 6.5), but the user decides whether the deletion should happen after all.
// The entry stays until then, or until the file is gone anyway.
type Kept struct {
	Path string    `json:"path"`
	By   string    `json:"by,omitempty"` // who deleted it
	At   time.Time `json:"at,omitzero"`  // when
}

const keptFile = "kept.json"

// LoadKept reads the open modify/delete decisions; a missing file means none.
func LoadKept(dir string) ([]Kept, error) {
	b, err := os.ReadFile(filepath.Join(dir, keptFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var k []Kept
	if err := json.Unmarshal(b, &k); err != nil {
		return nil, err
	}
	return k, nil
}

// SaveKept writes the list atomically; an empty list removes the file.
func SaveKept(dir string, k []Kept) error {
	p := filepath.Join(dir, keptFile)
	if len(k) == 0 {
		err := os.Remove(p)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	sort.Slice(k, func(i, j int) bool { return k[i].Path < k[j].Path })
	b, err := json.MarshalIndent(k, "", "  ")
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

// AddKept records entries; a newer entry for the same path replaces the older one.
func AddKept(dir string, add ...Kept) error {
	if len(add) == 0 {
		return nil
	}
	list, err := LoadKept(dir)
	if err != nil {
		return err
	}
	byPath := map[string]Kept{}
	for _, k := range append(list, add...) {
		byPath[k.Path] = k
	}
	list = list[:0]
	for _, k := range byPath {
		list = append(list, k)
	}
	return SaveKept(dir, list)
}
