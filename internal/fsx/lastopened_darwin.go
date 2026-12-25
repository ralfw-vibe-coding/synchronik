package fsx

import (
	"encoding/binary"
	"time"

	"golang.org/x/sys/unix"
)

// LastOpened returns when the file was last opened in an application, as macOS records
// it (extended attribute com.apple.lastuseddate#PS: seconds and nanoseconds, little
// endian). Programs that read a file and close it again (no lock, no open handle) still
// leave this trace when the file is opened via Finder, an open dialog or recent items.
// Note: git replaces files on checkout, which drops the attribute.
func LastOpened(path string) (time.Time, bool) {
	b := make([]byte, 16)
	n, err := unix.Getxattr(path, "com.apple.lastuseddate#PS", b)
	if err != nil || n < 16 {
		return time.Time{}, false
	}
	sec := int64(binary.LittleEndian.Uint64(b[0:8]))
	nsec := int64(binary.LittleEndian.Uint64(b[8:16]))
	return time.Unix(sec, nsec), true
}
