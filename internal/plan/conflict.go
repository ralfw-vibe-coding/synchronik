package plan

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"synchronik/internal/names"
)

// Conflict handling (architecture 6.4, 6.5). Basic rule: the version that reached the
// server first keeps the name; every other version becomes a conflicted copy.
// When merging, the remote side ("theirs") is always the one that was first on the server.

// Side identifies where a version comes from.
type Side int

const (
	Local  Side = 2 // stage 2 of a merge: our HEAD, not yet on the server
	Remote Side = 3 // stage 3 of a merge: the server
)

// Entry is one line of the conflicted-file info of "git merge-tree -z".
type Entry struct {
	Mode  string
	OID   string
	Stage int
	Path  string
}

// ParseMergeTreeZ parses the output of "git merge-tree --write-tree -z --no-messages".
func ParseMergeTreeZ(out string) (tree string, entries []Entry, err error) {
	fields := strings.Split(out, "\x00")
	tree = strings.TrimSpace(fields[0])
	if tree == "" {
		return "", nil, fmt.Errorf("merge-tree: no tree in output")
	}
	for _, f := range fields[1:] {
		if f == "" {
			continue
		}
		meta, p, ok := strings.Cut(f, "\t")
		parts := strings.Fields(meta)
		if !ok || len(parts) != 3 {
			return "", nil, fmt.Errorf("merge-tree: unexpected entry %q", f)
		}
		stage, err := strconv.Atoi(parts[2])
		if err != nil {
			return "", nil, fmt.Errorf("merge-tree: bad stage in %q", f)
		}
		entries = append(entries, Entry{Mode: parts[0], OID: parts[1], Stage: stage, Path: p})
	}
	return tree, entries, nil
}

// Blob is a file version: mode and object id.
type Blob struct {
	Mode string
	OID  string
}

// Placement puts a version under a path of the result.
type Placement struct {
	Path string
	Blob Blob
}

// Copy is a version that must be stored as a conflicted copy of Orig.
type Copy struct {
	Orig  string // path the copy name is derived from
	Side  Side   // whose version it is (for author and time in the name)
	Blob  Blob
	Cause string // why it became a copy (Cause…)
}

// Resolution says how to turn the merged tree into a tree without conflicts.
type Resolution struct {
	Remove []string    // paths to remove from the merged tree (they may contain conflict markers)
	Place  []Placement // versions to put under their original name
	Copies []Copy      // versions to store as conflicted copies
	Kept   []string    // modify/delete: the modified file was kept (message only)
}

// ResolveConflicts decides for every conflicted path (architecture 6.5):
//   - both sides have a version: the remote keeps the name, the local one becomes a copy
//     (all or nothing per file, even if parts could be merged)
//   - only one side has a version (modify against delete): the modification wins
//   - a version git moved aside ("name~branch", file against directory): the directory
//     stays, the file becomes a copy
//
// inLocal/inRemote report whether a path exists as a file in the local/remote commit.
func ResolveConflicts(entries []Entry, inLocal, inRemote func(string) bool) Resolution {
	type versions struct{ local, remote *Blob }
	byPath := map[string]*versions{}
	var paths []string
	for _, e := range entries {
		v := byPath[e.Path]
		if v == nil {
			v = &versions{}
			byPath[e.Path] = v
			paths = append(paths, e.Path)
		}
		b := Blob{Mode: e.Mode, OID: e.OID}
		switch Side(e.Stage) {
		case Local:
			v.local = &b
		case Remote:
			v.remote = &b
		}
	}
	sort.Strings(paths)

	var r Resolution
	for _, p := range paths {
		v := byPath[p]
		r.Remove = append(r.Remove, p)
		switch {
		case v.local != nil && v.remote != nil:
			r.Place = append(r.Place, Placement{Path: p, Blob: *v.remote})
			if *v.local != *v.remote {
				r.Copies = append(r.Copies, Copy{Orig: p, Side: Local, Blob: *v.local, Cause: CauseConcurrentEdit})
			}
		case v.remote != nil:
			if inRemote(p) {
				r.Place = append(r.Place, Placement{Path: p, Blob: *v.remote})
				r.Kept = append(r.Kept, p)
			} else {
				r.Copies = append(r.Copies, Copy{Orig: movedAsideOrig(p), Side: Remote, Blob: *v.remote, Cause: CauseFileVsFolder})
			}
		case v.local != nil:
			if inLocal(p) {
				r.Place = append(r.Place, Placement{Path: p, Blob: *v.local})
				r.Kept = append(r.Kept, p)
			} else {
				r.Copies = append(r.Copies, Copy{Orig: movedAsideOrig(p), Side: Local, Blob: *v.local, Cause: CauseFileVsFolder})
			}
		}
	}
	return r
}

// movedAsideOrig turns "dir/name~branch" back into "dir/name".
func movedAsideOrig(p string) string {
	dir, base := path.Split(p)
	if i := strings.LastIndex(base, "~"); i > 0 {
		base = base[:i]
	}
	return dir + base
}

// CaseCollisionMoves finds files of the merged result that differ from another file only
// in case or Unicode normalization (A18). Git does not see a conflict there, but on macOS
// and Windows only one of them could exist. The file that is on the server keeps its name;
// the others are returned and must become copies. Directory collisions are only reported.
func CaseCollisionMoves(paths []string, inRemote func(string) bool) (moves []string, dirGroups [][]string) {
	isFile := map[string]bool{}
	for _, p := range paths {
		isFile[p] = true
	}
	for _, g := range names.Collisions(paths) {
		allFiles := true
		for _, p := range g {
			allFiles = allFiles && isFile[p]
		}
		if !allFiles {
			dirGroups = append(dirGroups, g)
			continue
		}
		keep := g[0]
		for _, p := range g {
			if inRemote(p) {
				keep = p
				break
			}
		}
		for _, p := range g {
			if p != keep && !inRemote(p) {
				moves = append(moves, p)
			}
		}
	}
	sort.Strings(moves)
	return moves, dirGroups
}

const copyTimeLayout = "2006-01-02 15-04-05"

// ConflictCopyName builds "dir/abc (conflict 2026-12-24 21-20-32 bernd).docx" (architecture 6.4).
// t is the commit time of the version in the copy, user its author. n > 1 makes the name
// unique: "(conflict … bernd 2)".
func ConflictCopyName(orig string, t time.Time, user string, n int) string {
	dir, base := path.Split(orig)
	stem, ext := splitExt(base)
	tag := "conflict " + t.Format(copyTimeLayout)
	if u := cleanUser(user); u != "" {
		tag += " " + u
	}
	if n > 1 {
		tag += " " + strconv.Itoa(n)
	}
	return dir + stem + " (" + tag + ")" + ext
}

// splitExt splits "abc.docx" into "abc", ".docx". Names starting with a dot have no extension.
func splitExt(base string) (string, string) {
	i := strings.LastIndex(base, ".")
	if i <= 0 {
		return base, ""
	}
	return base[:i], base[i:]
}

// cleanUser makes a user name safe for file names on all systems.
func cleanUser(u string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(u) {
		switch {
		case r < 0x20, strings.ContainsRune(`/\:*?"<>|()`, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimRight(b.String(), ". ")
}

var copyPattern = regexp.MustCompile(`^(.*) \(conflict \d{4}-\d\d-\d\d \d\d-\d\d-\d\d[^()]*\)(\.[^.]*)?$`)

// ConflictCopyOrig reports whether p is a conflicted copy and returns the original path.
func ConflictCopyOrig(p string) (string, bool) {
	dir, base := path.Split(p)
	m := copyPattern.FindStringSubmatch(base)
	if m == nil || m[1] == "" {
		return "", false
	}
	return dir + m[1] + m[2], true
}

// OpenConflicts groups all conflicted copies among paths by their original path.
func OpenConflicts(paths []string) map[string][]string {
	open := map[string][]string{}
	for _, p := range paths {
		if orig, ok := ConflictCopyOrig(p); ok {
			open[orig] = append(open[orig], p)
		}
	}
	for _, c := range open {
		sort.Strings(c)
	}
	return open
}

var copyTagPattern = regexp.MustCompile(` \(conflict (\d{4}-\d\d-\d\d \d\d-\d\d-\d\d)([^()]*)\)(\.[^.]*)?$`)

// ConflictCopyVersion reads time and user of the version in a conflicted copy from its
// name (ConflictCopyName). A trailing number that only makes the name unique is dropped.
func ConflictCopyVersion(p string) (at time.Time, user string, ok bool) {
	m := copyTagPattern.FindStringSubmatch(path.Base(p))
	if m == nil {
		return time.Time{}, "", false
	}
	at, err := time.ParseInLocation(copyTimeLayout, m[1], time.Local)
	if err != nil {
		return time.Time{}, "", false
	}
	f := strings.Fields(m[2])
	if len(f) > 1 {
		if _, err := strconv.Atoi(f[len(f)-1]); err == nil {
			f = f[:len(f)-1]
		}
	}
	return at, strings.Join(f, " "), true
}

// KeptVersionName is the name a conflicted copy gets when the user keeps both versions:
// "abc (conflict 2026-12-24 21-20-32 bernd).docx" -> "abc (version 2026-12-24 21-20-32 bernd).docx".
// It no longer counts as an open conflict.
func KeptVersionName(copyPath string) string {
	dir, base := path.Split(copyPath)
	i := strings.LastIndex(base, " (conflict ")
	if i < 0 {
		return copyPath
	}
	return dir + base[:i] + " (version " + base[i+len(" (conflict "):]
}

// OldestFirst sorts conflicted copies by the time of their version (from the name), so the
// oldest is offered first; equal times keep the name order.
func OldestFirst(copies []string) []string {
	out := append([]string(nil), copies...)
	sort.SliceStable(out, func(i, j int) bool {
		a, _, _ := ConflictCopyVersion(out[i])
		b, _, _ := ConflictCopyVersion(out[j])
		if !a.Equal(b) {
			return a.Before(b)
		}
		return out[i] < out[j]
	})
	return out
}
