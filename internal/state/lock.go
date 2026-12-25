// Package state manages synk's per-repository files in .git/synk/:
// the lock that guarantees one sync pass at a time (L6) and the last status.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ErrLocked is returned when another live synk process holds the lock.
var ErrLocked = errors.New("repository is locked by another synk process")

type lockInfo struct {
	PID  int       `json:"pid"`
	Host string    `json:"host"`
	Time time.Time `json:"time"`
}

// Lock is a held repository lock.
type Lock struct{ path string }

// Acquire takes the lock in dir (.git/synk). A lock left behind by a process that
// no longer runs on this host is taken over (crash recovery, A11).
func Acquire(dir string) (*Lock, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "lock")
	host, _ := os.Hostname()
	data, _ := json.Marshal(lockInfo{PID: os.Getpid(), Host: host, Time: time.Now()})

	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			_, werr := f.Write(data)
			cerr := f.Close()
			if werr != nil || cerr != nil {
				os.Remove(path)
				return nil, fmt.Errorf("writing lock: %v %v", werr, cerr)
			}
			return &Lock{path: path}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if !isStale(path, host) {
			return nil, ErrLocked
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return nil, ErrLocked
}

// Release frees the lock.
func (l *Lock) Release() error {
	return os.Remove(l.path)
}

func isStale(path, host string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var li lockInfo
	if json.Unmarshal(b, &li) != nil {
		// Unreadable lock (e.g. crash while writing): stale only if old.
		fi, err := os.Stat(path)
		return err == nil && time.Since(fi.ModTime()) > time.Minute
	}
	if li.Host != host {
		return false // cannot check processes on other hosts
	}
	return !processAlive(li.PID)
}

// Held reports whether a live process holds the lock in dir.
func Held(dir string) bool {
	path := filepath.Join(dir, "lock")
	if _, err := os.Stat(path); err != nil {
		return false
	}
	host, _ := os.Hostname()
	return !isStale(path, host)
}
