package plan

import (
	"strings"
	"time"
)

// Versions: the earlier versions of one file and the deleted files of a folder, for
// "synk versions" and "synk restore" (F16, GUI screen 7).

// VersionLogFormat is the git log --format for ParseVersions (with --raw -z --no-abbrev):
// a record starts with \x1e; hash, author name, author email, author date and subject,
// each ending with \x1f.
const VersionLogFormat = "%x1e%H%x1f%an%x1f%ae%x1f%aI%x1f%s%x1f"

// Version is one state of a file in the history.
type Version struct {
	Commit  string    `json:"commit"`
	Time    time.Time `json:"time"`
	Author  string    `json:"author"`
	Email   string    `json:"email"`
	Subject string    `json:"subject"`
	Change  string    `json:"change"` // added, modified, renamed, deleted
	Path    string    `json:"path"`   // name of the file in this version
	From    string    `json:"from,omitempty"`
	Blob    string    `json:"blob,omitempty"` // content id; empty for a deletion
	Current bool      `json:"current,omitempty"`

	copied bool // the file came into being as a copy of another one (status C)
}

// Restorable reports whether the version has content (a deletion has none).
func (v Version) Restorable() bool { return v.Change != ChangeDeleted && v.Blob != "" }

const zeroOID = "0000000000000000000000000000000000000000"

// ParseVersions reads the output of
// git log --follow --raw -z --no-abbrev --format=VersionLogFormat -- <file>
// (newest first) and returns the versions, newest first. Entries that do not change the
// content (e.g. a merge that only brings a version already listed) are dropped, so
// every version appears once.
func ParseVersions(out string) []Version {
	var all []Version
	for _, rec := range strings.Split(out, "\x1e") {
		es := rawEntries(rec)
		if len(es) == 0 {
			continue
		}
		all = append(all, es[0]) // one file per commit (--follow)
		// --follow also follows copies. The source of a copy is another file that went on
		// with its own history, so the history of this one starts here.
		if es[0].copied {
			break
		}
	}
	// Oldest first: keep an entry only if it changes something.
	var kept []Version
	last := ""
	for i := len(all) - 1; i >= 0; i-- {
		v := all[i]
		if v.Change != ChangeDeleted && v.Change != ChangeRenamed && v.Blob == last {
			continue
		}
		kept = append(kept, v)
		last = v.Blob
	}
	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}
	return kept
}

// rawEntries reads one record of a VersionLogFormat log with --raw -z: the commit and
// one entry per changed file.
func rawEntries(rec string) []Version {
	f := strings.SplitN(rec, "\x1f", 6)
	if len(f) < 6 {
		return nil
	}
	v := Version{Commit: f[0], Author: f[1], Email: f[2], Subject: f[4]}
	v.Time, _ = time.Parse(time.RFC3339, f[3])
	var res []Version
	tokens := strings.Split(strings.TrimLeft(f[5], "\x00\n"), "\x00")
	for i := 0; i < len(tokens); i++ {
		meta := strings.TrimSpace(tokens[i])
		if !strings.HasPrefix(meta, ":") {
			continue
		}
		parts := strings.Fields(meta) // :oldmode newmode oldsha newsha status
		if len(parts) < 5 || i+1 >= len(tokens) {
			break
		}
		status := parts[4]
		w := v
		w.Blob = parts[3]
		if w.Blob == zeroOID {
			w.Blob = ""
		}
		switch status[0] {
		case 'R', 'C':
			if i+2 >= len(tokens) {
				return res
			}
			w.Change, w.From, w.Path = ChangeRenamed, tokens[i+1], tokens[i+2]
			if status[0] == 'C' {
				w.Change, w.From, w.copied = ChangeAdded, "", true
			}
			i += 2
		default:
			w.Change, w.Path = changeOf(status[0]), tokens[i+1]
			i++
		}
		res = append(res, w)
	}
	return res
}

// CountVersions reads the log of the whole folder (git log -M100% --diff-merges=first-parent
// --raw -z --no-abbrev --format=VersionLogFormat, newest first) and returns how many
// versions each path has, counted like ParseVersions: a rename carries the count over to
// the new name and is a version itself, a deletion is one, an entry that does not change
// the content is none. Deleted paths keep their count.
func CountVersions(out string) map[string]int {
	recs := strings.Split(out, "\x1e")
	type state struct {
		n    int
		blob string
	}
	at := map[string]*state{}
	for i := len(recs) - 1; i >= 0; i-- { // oldest first
		for _, e := range rawEntries(recs[i]) {
			switch e.Change {
			case ChangeRenamed:
				s := at[e.From]
				if s == nil {
					s = &state{}
				}
				delete(at, e.From)
				at[e.Path] = &state{n: s.n + 1, blob: e.Blob}
			default:
				s := at[e.Path]
				if s == nil {
					s = &state{}
					at[e.Path] = s
				}
				if e.Change == ChangeDeleted || e.Blob != s.blob {
					s.n++
				}
				s.blob = e.Blob
			}
		}
	}
	res := make(map[string]int, len(at))
	for p, s := range at {
		res[p] = s.n
	}
	return res
}

// MarkCurrent marks the newest version whose content is the file's content in HEAD.
func MarkCurrent(vs []Version, headBlob string) {
	if headBlob == "" {
		return
	}
	for i := range vs {
		if vs[i].Blob == headBlob {
			vs[i].Current = true
			return
		}
	}
}

// DeletedFile is a file that existed once and is gone now.
type DeletedFile struct {
	Path   string    `json:"path"`
	Time   time.Time `json:"time"`   // when it was deleted
	Author string    `json:"author"` // who deleted it
	Commit string    `json:"commit"` // the deleting commit
}

// DeletedLogFormat is the git log --format for ParseDeleted
// (with --diff-filter=D --name-only -z).
const DeletedLogFormat = "%x1e%H%x1f%an%x1f%aI%x1f"

// ParseDeleted reads git log --diff-filter=D --name-only -z --format=DeletedLogFormat
// (newest first) and returns each deleted path once, with its newest deletion, except
// paths that exist now.
func ParseDeleted(out string, exists map[string]bool) []DeletedFile {
	seen := map[string]bool{}
	var res []DeletedFile
	for _, rec := range strings.Split(out, "\x1e") {
		f := strings.SplitN(rec, "\x1f", 4)
		if len(f) < 4 {
			continue
		}
		t, _ := time.Parse(time.RFC3339, f[2])
		for _, p := range strings.Split(f[3], "\x00") {
			p = strings.TrimLeft(p, "\n")
			if p == "" || seen[p] || exists[p] {
				continue
			}
			seen[p] = true
			res = append(res, DeletedFile{Path: p, Time: t, Author: f[1], Commit: f[0]})
		}
	}
	return res
}

// RestoreMessage is the subject of the commit that brings back an earlier version.
func RestoreMessage(path string, of time.Time) string {
	return "synk: restored " + path + " (version of " + of.Local().Format("2006-01-02 15:04") + ")"
}
