package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Arrival records that synk wrote a new version of a file from the server, to detect a
// later save based on the version before (architecture 6.3, "stale saves").
type Arrival struct {
	Path     string    `json:"path"`
	Time     time.Time `json:"time"`               // when synk wrote the new version
	Old      string    `json:"old"`                // blob the file had before (what a stale program holds)
	Opened   time.Time `json:"opened"`             // when the old version was last opened in an application
	Resolved string    `json:"resolved,omitempty"` // blob synk wrote after merging a stale save
}

const arrivalsFile = "arrivals.json"

// LoadArrivals reads the arrival records; entries older than ttl are dropped.
func LoadArrivals(dir string, now time.Time, ttl time.Duration) (map[string]Arrival, error) {
	res := map[string]Arrival{}
	b, err := os.ReadFile(filepath.Join(dir, arrivalsFile))
	if errors.Is(err, os.ErrNotExist) {
		return res, nil
	}
	if err != nil {
		return res, err
	}
	var list []Arrival
	if err := json.Unmarshal(b, &list); err != nil {
		return res, nil // a damaged file only costs the detection, never data
	}
	for _, a := range list {
		if now.Sub(a.Time) < ttl {
			res[a.Path] = a
		}
	}
	return res, nil
}

// SaveArrivals writes the arrival records atomically; none removes the file.
func SaveArrivals(dir string, m map[string]Arrival) error {
	p := filepath.Join(dir, arrivalsFile)
	if len(m) == 0 {
		err := os.Remove(p)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	list := make([]Arrival, 0, len(m))
	for _, a := range m {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	b, err := json.MarshalIndent(list, "", "  ")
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
