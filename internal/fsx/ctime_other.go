//go:build !darwin && !linux

package fsx

import (
	"os"
	"time"
)

// Windows has no status change time; the modification time must do.
func statusChangeTime(fi os.FileInfo) (time.Time, bool) { return time.Time{}, false }
