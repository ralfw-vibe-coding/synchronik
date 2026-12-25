package plan

import "time"

// DefaultSyncInterval is how often "synk watch" runs a pass per repository (F7).
const DefaultSyncInterval = time.Minute

// SyncInterval parses git config synk.interval (a Go duration). Empty, invalid or
// too short values (under 5 seconds) give the default.
func SyncInterval(configured string) time.Duration {
	d, err := time.ParseDuration(configured)
	if err != nil || d < 5*time.Second {
		return DefaultSyncInterval
	}
	return d
}

// NextPass decides when "synk watch" runs the next pass of a repository (architecture 2):
// normally after the interval; earlier when local changes become ready to commit
// (readyAt, from waiting_for_quiet_time); soon when another git operation was running.
func NextPass(status string, readyAt, now time.Time, interval time.Duration) time.Time {
	next := now.Add(interval)
	if status == "busy" {
		if soon := now.Add(10 * time.Second); soon.Before(next) {
			next = soon
		}
	}
	if !readyAt.IsZero() {
		at := readyAt.Add(time.Second) // just after the quiet time ended
		if at.Before(now.Add(time.Second)) {
			at = now.Add(time.Second)
		}
		if at.Before(next) {
			next = at
		}
	}
	return next
}
