package plan

// ExcludePatterns are gitignore patterns for files that must never be synchronized
// (requirement F9): operating system metadata, temp files and application lock files.
// synk writes them as a managed block into .git/info/exclude of each clone, so git
// itself (and any other git tool) ignores them.
var ExcludePatterns = []string{
	// macOS
	".DS_Store",
	"._*",
	".Spotlight-V100/",
	".Trashes/",
	".fseventsd/",
	".TemporaryItems/",
	"Icon\r",
	// Windows
	"Thumbs.db",
	"ehthumbs.db",
	"desktop.ini",
	"$RECYCLE.BIN/",
	// Office lock and temp files
	"~$*",
	"~WRL*.tmp",
	// LibreOffice lock files
	".~lock.*#",
	// generic temp files
	"*.tmp",
}

// ExcludeBlock is the managed block for .git/info/exclude.
func ExcludeBlock() string {
	return ManagedBlock(ExcludePatterns)
}
