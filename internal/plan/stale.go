package plan

import (
	"path"
	"strings"
	"time"
)

// Stale saves (architecture 6.3): many programs read a file, close it and keep the content
// in memory, without lock file or open handle. If such a program had the file open before
// synk wrote a newer version and saves afterwards, it writes its old state over the newer
// version ("lost update"). synk notices this from two times: when it wrote the new
// version (arrival) and when the file was last opened.

// ArrivalTTL is how long synk remembers that it wrote a new version of a file.
const ArrivalTTL = 24 * time.Hour

// StaleSave reports whether a local save is probably based on the version before the
// arrival: the old version had been opened in an application (openedBefore, read before
// synk replaced the file), the file was not opened again since the arrival (lastOpened,
// if known now), and it was saved after the arrival. Files that were never opened in an
// application (scripts, AI agents) are never considered stale.
func StaleSave(openedBefore time.Time, arrival time.Time, lastOpened time.Time, lastKnown bool, saved time.Time) bool {
	if openedBefore.IsZero() || !openedBefore.Before(arrival) {
		return false
	}
	if lastKnown && lastOpened.After(arrival) {
		return false // opened the new version
	}
	return saved.After(arrival)
}

// IsTextPath reports whether a file is kept as text in git (not LFS) and can therefore
// be merged line by line (architecture 6.1).
func IsTextPath(p string) bool {
	base := strings.ToLower(path.Base(p))
	i := strings.LastIndex(base, ".")
	if i < 0 {
		return false
	}
	ext := base[i+1:]
	for _, t := range TextExtensions {
		if ext == t {
			return true
		}
	}
	return false
}
