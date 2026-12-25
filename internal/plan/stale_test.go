package plan

import (
	"testing"
	"time"
)

func TestStaleSave(t *testing.T) {
	arrival := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	before, after := arrival.Add(-time.Minute), arrival.Add(time.Minute)
	var never time.Time
	cases := []struct {
		name               string
		openedBefore, last time.Time
		lastKnown          bool
		saved              time.Time
		want               bool
	}{
		{"GridCraft: opened old, saved over new", before, never, false, after, true},
		{"attribute still from before", before, before, true, after, true},
		{"opened the new version", before, after, true, after, false},
		{"never opened in an app (script, agent)", never, never, false, after, false},
		{"saved before arrival", before, never, false, before, false},
	}
	for _, c := range cases {
		if got := StaleSave(c.openedBefore, arrival, c.last, c.lastKnown, c.saved); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestIsTextPath(t *testing.T) {
	for p, want := range map[string]bool{"a/Notiz.MD": true, "x.csv": true, "b.xlsx": false, "Makefile": false, "c.json": true} {
		if IsTextPath(p) != want {
			t.Errorf("IsTextPath(%q) != %v", p, want)
		}
	}
}
