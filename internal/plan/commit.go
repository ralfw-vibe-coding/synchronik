package plan

import (
	"fmt"
	"strings"

	"synchronik/internal/git"
)

// Commit kinds (trailer Synk-Kind, architecture 6.2).
const (
	KindChanges   = "changes"
	KindDeletions = "deletions"
	KindMerge     = "merge"
	KindConflict  = "conflict"
)

// Counts summarizes a set of staged changes.
type Counts struct {
	Modified, Added, Deleted, Renamed int
}

// Total is the number of changed paths.
func (c Counts) Total() int { return c.Modified + c.Added + c.Deleted + c.Renamed }

// CountChanges counts staged changes from "git diff --cached --name-status".
func CountChanges(ns []git.NameStatus) Counts {
	var c Counts
	for _, n := range ns {
		switch n.Status {
		case 'A', 'C':
			c.Added++
		case 'D':
			c.Deleted++
		case 'R':
			c.Renamed++
		default:
			c.Modified++
		}
	}
	return c
}

// Subject is the commit subject line, e.g. "synk: 3 modified, 1 added".
func (c Counts) Subject() string {
	var parts []string
	add := func(n int, word string) {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, word))
		}
	}
	add(c.Modified, "modified")
	add(c.Added, "added")
	add(c.Deleted, "deleted")
	add(c.Renamed, "renamed")
	if len(parts) == 0 {
		return "synk: no changes"
	}
	return "synk: " + strings.Join(parts, ", ")
}

// CommitMessage builds a full commit message with synk's trailers.
func CommitMessage(subject, kind, host, version string, extra ...string) string {
	var b strings.Builder
	b.WriteString(subject + "\n\n")
	b.WriteString("Synk-Kind: " + kind + "\n")
	for _, e := range extra {
		b.WriteString(e + "\n")
	}
	b.WriteString("Synk-Host: " + host + "\n")
	b.WriteString("Synk-Version: " + version + "\n")
	return b.String()
}
