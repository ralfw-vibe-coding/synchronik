package plan

import (
	"path"
	"strings"
	"time"
)

// DefaultQuietTime is how long a file must stay unchanged before it is committed (F7).
const DefaultQuietTime = 2 * time.Minute

// QuietTime parses the configured quiet time (git config synk.quietTime, a Go duration
// like "2m" or "30s"). Empty or invalid values give the default.
func QuietTime(configured string) time.Duration {
	if configured == "" {
		return DefaultQuietTime
	}
	d, err := time.ParseDuration(configured)
	if err != nil || d < 0 {
		return DefaultQuietTime
	}
	return d
}

// IsQuiet reports whether something last changed at changed has been left alone long
// enough to be committed (architecture 6.3, A8).
func IsQuiet(changed, now time.Time, quiet time.Duration) bool {
	return !now.Before(changed.Add(quiet))
}

// OpenByLockFile reports whether an application signals with a lock file next to the
// file that it has the file open (architecture 6.3, stage 1). siblings are the names
// in the same folder.
//   - Microsoft Office: "~$" plus the name; Word drops leading characters of long names,
//     so the rest of the lock file name only has to be an end of the file name.
//   - LibreOffice: ".~lock.<name>#".
func OpenByLockFile(p string, siblings []string) bool {
	name := path.Base(p)
	for _, s := range siblings {
		if s == ".~lock."+name+"#" {
			return true
		}
		if rest, ok := strings.CutPrefix(s, "~$"); ok && rest != "" &&
			strings.HasSuffix(name, rest) && len(name)-len(rest) <= 2 {
			return true
		}
	}
	return false
}

// Read-only system services that open files only to show or index them (architecture 6.3).
// A file held open only by them may still be replaced or deleted: they never save.
var readOnlyServices = []string{
	"QuickLook", "QuickLookUIService", "QuickLookSatellite", "quicklookd", // Finder preview
	"QLPreviewGenerationExtension",
	"com.apple.quicklook.ThumbnailsAgent", "com.apple.quicklook.thumbnail", // thumbnails
	"ImageThumbnailExtension", "TextThumbnailExtension", "OfficeThumbnailExtension",
	"AudiovisualThumbnailExtension", "WebThumbnailExtension", "FontThumbnailExtension",
	"PackageThumbnailExtension", "ContactThumbnailExtension", "BooksThumbnail",
	"mds", "mds_stores", "mdworker", "mdworker_shared", "mdbulkimport", "corespotlightd", // Spotlight
}

// HeldOpen reports whether a file open in these processes (command names) must not be
// touched. Unknown processes ("") count as holding the file.
func HeldOpen(processes []string) bool {
	for _, p := range processes {
		if !isReadOnlyService(p) {
			return true
		}
	}
	return false
}

func isReadOnlyService(name string) bool {
	for _, s := range readOnlyServices {
		if name == s || strings.HasPrefix(name, s+".") { // e.g. "com.apple.quicklook.thumbnail.xpc"
			return true
		}
	}
	return false
}
