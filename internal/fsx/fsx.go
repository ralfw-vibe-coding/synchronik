// Package fsx is synk's thin adapter to the file system (architecture L8): change times,
// files being written and files opened by other programs. It makes no decisions.
package fsx

import (
	"os"
	"time"
)

// ChangeTime is the latest time the file's content or metadata changed. On macOS and
// Linux this includes the status change time (ctime), which a copy cannot backdate,
// so a file copied in with an old modification time still counts as just changed.
func ChangeTime(fi os.FileInfo) time.Time {
	t := fi.ModTime()
	if c, ok := statusChangeTime(fi); ok && c.After(t) {
		t = c
	}
	return t
}
