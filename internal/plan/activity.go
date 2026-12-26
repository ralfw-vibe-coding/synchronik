package plan

import (
	"sort"
	"strings"
	"time"
)

// Activity: what happened in a folder, one entry per commit, for "synk log" and the GUI.

// File change kinds in an activity entry.
const (
	ChangeAdded    = "added"
	ChangeModified = "modified"
	ChangeDeleted  = "deleted"
	ChangeRenamed  = "renamed"
)

// MaxActivityFiles is how many files an entry lists; FilesTotal has the full count.
const MaxActivityFiles = 200

// ActivityFile is one changed file of a commit.
type ActivityFile struct {
	Change string `json:"change"`
	Path   string `json:"path"`
	From   string `json:"from,omitempty"` // old path of a renamed file
}

// ActivityEntry is one commit as the activity shows it.
type ActivityEntry struct {
	Repo       string         `json:"repo,omitempty"` // folder, set by the caller
	Commit     string         `json:"commit"`
	Time       time.Time      `json:"time"`
	Author     string         `json:"author"`
	Email      string         `json:"email"`
	Kind       string         `json:"kind"` // Synk-Kind (changes, deletions, merge, conflict), "" for other tools' commits
	Subject    string         `json:"subject"`
	Host       string         `json:"host,omitempty"`
	Conflicts  int            `json:"conflicts,omitempty"`
	Merge      bool           `json:"merge,omitempty"`
	Pushed     bool           `json:"pushed"` // false: only on this computer so far
	Files      []ActivityFile `json:"files"`
	FilesTotal int            `json:"files_total"`
}

// ActivityLogFormat is the git log --format for ParseActivity (with -z --name-status).
// Fields: hash, parents, author name, author email, author date, subject, trailers
// Synk-Kind, Synk-Host, Synk-Conflicts; each field ends with \x1f, a record starts with \x1e.
const ActivityLogFormat = "%x1e%H%x1f%P%x1f%an%x1f%ae%x1f%aI%x1f%s%x1f" +
	"%(trailers:key=Synk-Kind,valueonly,separator=%x2C)%x1f" +
	"%(trailers:key=Synk-Host,valueonly,separator=%x2C)%x1f" +
	"%(trailers:key=Synk-Conflicts,valueonly,separator=%x2C)%x1f"

// ParseActivity reads the output of
// git log -z --name-status --format=ActivityLogFormat.
// Merge commits are kept only if they created conflicted copies: an ordinary merge only
// brings changes that have their own entries already.
func ParseActivity(out string) []ActivityEntry {
	var entries []ActivityEntry
	for _, rec := range strings.Split(out, "\x1e") {
		if strings.TrimSpace(rec) == "" {
			continue
		}
		f := strings.SplitN(rec, "\x1f", 10)
		if len(f) < 10 {
			continue
		}
		e := ActivityEntry{
			Commit:  f[0],
			Author:  f[2],
			Email:   f[3],
			Subject: f[5],
			Kind:    strings.TrimSpace(f[6]),
			Host:    strings.TrimSpace(f[7]),
			Merge:   len(strings.Fields(f[1])) > 1,
		}
		e.Time, _ = time.Parse(time.RFC3339, f[4])
		if n := strings.TrimSpace(f[8]); n != "" {
			e.Conflicts = atoiOr(n, 0)
		}
		if e.Merge && e.Kind != KindConflict {
			continue
		}
		e.Files = []ActivityFile{}
		tokens := strings.Split(strings.TrimLeft(f[9], "\x00\n"), "\x00")
		for i := 0; i < len(tokens); i++ {
			status := strings.TrimSpace(tokens[i])
			if status == "" {
				continue
			}
			var file ActivityFile
			switch status[0] {
			case 'R', 'C': // status, old path, new path
				if i+2 >= len(tokens) {
					i = len(tokens)
					continue
				}
				if status[0] == 'R' {
					file = ActivityFile{Change: ChangeRenamed, From: tokens[i+1], Path: tokens[i+2]}
				} else {
					file = ActivityFile{Change: ChangeAdded, Path: tokens[i+2]}
				}
				i += 2
			default: // status, path
				if i+1 >= len(tokens) {
					i = len(tokens)
					continue
				}
				file = ActivityFile{Change: changeOf(status[0]), Path: tokens[i+1]}
				i++
			}
			e.FilesTotal++
			if len(e.Files) < MaxActivityFiles {
				e.Files = append(e.Files, file)
			}
		}
		entries = append(entries, e)
	}
	return entries
}

func changeOf(s byte) string {
	switch s {
	case 'A':
		return ChangeAdded
	case 'D':
		return ChangeDeleted
	}
	return ChangeModified // M, T (type change), U
}

func atoiOr(s string, def int) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return def
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// MergeActivity combines the entries of several folders, newest first, at most limit
// entries (limit <= 0: all).
func MergeActivity(lists [][]ActivityEntry, limit int) []ActivityEntry {
	all := []ActivityEntry{}
	for _, l := range lists {
		all = append(all, l...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Time.After(all[j].Time) })
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all
}
