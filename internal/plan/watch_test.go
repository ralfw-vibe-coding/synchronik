package plan

import (
	"testing"
	"time"
)

func TestNextPass(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	min := time.Minute
	cases := []struct {
		name    string
		status  string
		readyAt time.Time
		want    time.Time
	}{
		{"synced: interval", "synced", time.Time{}, now.Add(min)},
		{"busy: soon", "busy", time.Time{}, now.Add(10 * time.Second)},
		{"quiet time ends earlier", "pending", now.Add(20 * time.Second), now.Add(21 * time.Second)},
		{"quiet time ends later", "pending", now.Add(5 * min), now.Add(min)},
		{"ready in the past", "pending", now.Add(-time.Hour), now.Add(time.Second)},
	}
	for _, c := range cases {
		if got := NextPass(c.status, c.readyAt, now, min); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", c.name, got.Sub(now), c.want.Sub(now))
		}
	}
	if SyncInterval("") != DefaultSyncInterval || SyncInterval("1s") != DefaultSyncInterval || SyncInterval("30s") != 30*time.Second {
		t.Error("SyncInterval")
	}
}
