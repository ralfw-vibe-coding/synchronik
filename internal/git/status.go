package git

import "strings"

// StatusEntry is one line of "git status --porcelain=v1 -z".
type StatusEntry struct {
	X, Y     byte   // index and work tree status, e.g. 'M', 'A', 'D', 'R', '?'
	Path     string // current path
	OrigPath string // original path for renames/copies
}

// Untracked reports whether the entry is an untracked file.
func (e StatusEntry) Untracked() bool { return e.X == '?' && e.Y == '?' }

// ParseStatusZ parses the output of "git status --porcelain=v1 -z".
func ParseStatusZ(out string) []StatusEntry {
	var es []StatusEntry
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		e := StatusEntry{X: f[0], Y: f[1], Path: f[3:]}
		if (e.X == 'R' || e.X == 'C') && i+1 < len(fields) {
			i++
			e.OrigPath = fields[i]
		}
		es = append(es, e)
	}
	return es
}

// NameStatus is one entry of "git diff --name-status -z".
type NameStatus struct {
	Status   byte // 'A', 'M', 'D', 'R', 'C', 'T'
	Path     string
	OrigPath string // for renames/copies
}

// ParseNameStatusZ parses the output of "git diff --name-status -z".
func ParseNameStatusZ(out string) []NameStatus {
	var ns []NameStatus
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if f == "" {
			continue
		}
		s := NameStatus{Status: f[0]}
		if (s.Status == 'R' || s.Status == 'C') && i+2 < len(fields) {
			s.OrigPath, s.Path = fields[i+1], fields[i+2]
			i += 2
		} else if i+1 < len(fields) {
			s.Path = fields[i+1]
			i++
		}
		ns = append(ns, s)
	}
	return ns
}
