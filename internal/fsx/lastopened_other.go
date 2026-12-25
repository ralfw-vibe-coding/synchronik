//go:build !darwin

package fsx

import "time"

// LastOpened is only known on macOS so far (Windows: recent items, to be checked).
func LastOpened(path string) (time.Time, bool) { return time.Time{}, false }
