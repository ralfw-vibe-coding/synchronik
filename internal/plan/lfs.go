package plan

import (
	"strings"
	"time"
	"unicode"
)

// TextExtensions are the file types that stay in plain git, so they can be merged.
// Everything else goes through Git LFS (architecture 6.1).
var TextExtensions = []string{
	"txt", "md", "markdown", "csv", "tsv",
	"json", "jsonl", "yaml", "yml", "toml", "ini", "cfg", "conf",
	"xml", "html", "htm", "css", "js", "mjs", "ts", "svg",
	"sh", "bash", "zsh", "bat", "cmd", "ps1", "py", "rb", "sql",
	"log", "tex", "bib", "ics", "vcf",
}

// gitControlFiles must never go through LFS.
var gitControlFiles = []string{".gitattributes", ".gitignore", ".lfsconfig"}

const notLFS = "!filter !diff !merge"

// AttributesBlock is the managed block for .gitattributes:
// everything through LFS and without end-of-line conversion, except text formats and git control files.
func AttributesBlock() string {
	lines := []string{"* filter=lfs diff=lfs merge=lfs -text"}
	for _, f := range gitControlFiles {
		lines = append(lines, f+" "+notLFS)
	}
	for _, ext := range TextExtensions {
		lines = append(lines, "*."+caseInsensitive(ext)+" "+notLFS)
	}
	return ManagedBlock(lines)
}

// caseInsensitive turns "md" into "[mM][dD]", because .gitattributes patterns are case-sensitive.
func caseInsensitive(s string) string {
	var b strings.Builder
	for _, r := range s {
		lo, up := unicode.ToLower(r), unicode.ToUpper(r)
		if lo == up {
			b.WriteRune(r)
			continue
		}
		b.WriteString("[" + string(lo) + string(up) + "]")
	}
	return b.String()
}

// DefaultLFSPruneInterval is how often old LFS versions are removed from a clone (N2).
const DefaultLFSPruneInterval = 24 * time.Hour

// LFSPruneInterval parses git config synk.lfsPruneInterval (a Go duration).
// Empty or invalid values give the default; 0 prunes after every pass.
func LFSPruneInterval(configured string) time.Duration {
	if configured == "" {
		return DefaultLFSPruneInterval
	}
	d, err := time.ParseDuration(configured)
	if err != nil || d < 0 {
		return DefaultLFSPruneInterval
	}
	return d
}
