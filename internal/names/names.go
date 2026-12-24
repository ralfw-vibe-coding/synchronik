// Package names checks file paths against the strictest rules of macOS and Windows
// (requirement F11). It is pure logic without I/O (architecture guideline L7).
//
// All paths are repository-relative and "/"-separated, as git reports them.
package names

import (
	"sort"
	"strings"
	"unicode/utf16"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Problem codes. They are part of the status interface to the GUI and must stay stable.
const (
	ForbiddenChar    = "forbidden_char"        // < > : " | ? * \ or control character
	ReservedName     = "reserved_name"         // CON, PRN, AUX, NUL, COM1–9, LPT1–9 (also with extension)
	TrailingDotSpace = "trailing_dot_or_space" // component ends with "." or " "
	PathTooLong      = "path_too_long"         // absolute path longer than MaxPath
	NotNFC           = "not_nfc"               // name not in Unicode normal form C
	CaseCollision    = "case_collision"        // differs from another path only in case or normalization
)

// MaxPath is the longest absolute path (in UTF-16 code units, as Windows counts) synk accepts.
// It stays below the Windows limit of 260 to leave room for Office temp files and conflict copies.
const MaxPath = 240

// Problem describes why a path cannot be synchronized safely.
type Problem struct {
	Path   string `json:"path"`
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

var reserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// Check returns all problems of a single path. rootLen is the length of the absolute
// path of the repository folder (UTF-16 code units); the full path length is checked against MaxPath.
func Check(rel string, rootLen int) []Problem {
	var ps []Problem
	add := func(code, detail string) { ps = append(ps, Problem{Path: rel, Code: code, Detail: detail}) }

	for _, comp := range strings.Split(rel, "/") {
		if c, ok := forbiddenChar(comp); ok {
			add(ForbiddenChar, string(c))
		}
		if isReserved(comp) {
			add(ReservedName, comp)
		}
		if strings.HasSuffix(comp, ".") || strings.HasSuffix(comp, " ") {
			add(TrailingDotSpace, comp)
		}
	}
	if !norm.NFC.IsNormalString(rel) {
		add(NotNFC, "")
	}
	if n := rootLen + 1 + utf16Len(rel); n > MaxPath {
		add(PathTooLong, "")
	}
	return ps
}

func forbiddenChar(s string) (rune, bool) {
	for _, r := range s {
		if r < 0x20 || strings.ContainsRune(`<>:"|?*\`, r) {
			return r, true
		}
	}
	return 0, false
}

func isReserved(comp string) bool {
	base := comp
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	return reserved[strings.ToUpper(strings.TrimRight(base, " "))]
}

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

var folder = cases.Fold()

// FoldKey is the identity of a path on a case-insensitive, normalization-insensitive file system.
func FoldKey(p string) string {
	return folder.String(norm.NFC.String(p))
}

// Collisions finds paths (files or directories) that would land on the same name on
// macOS or Windows because they differ only in case or Unicode normalization.
// Each returned group lists the distinct colliding paths, sorted; groups are sorted too.
// Directory collisions are reported with the directory paths, e.g. ["Projekte", "projekte"].
func Collisions(paths []string) [][]string {
	byKey := map[string]map[string]bool{}
	for _, p := range paths {
		comps := strings.Split(p, "/")
		for i := range comps {
			prefix := strings.Join(comps[:i+1], "/")
			k := FoldKey(prefix)
			if byKey[k] == nil {
				byKey[k] = map[string]bool{}
			}
			byKey[k][prefix] = true
		}
	}
	var groups [][]string
	for _, set := range byKey {
		if len(set) < 2 {
			continue
		}
		g := make([]string, 0, len(set))
		for p := range set {
			g = append(g, p)
		}
		sort.Strings(g)
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i][0] < groups[j][0] })
	return groups
}

// CollisionProblems turns collision groups into problems. In each group the path that
// already exists in the repository (tracked) keeps its name; the others are reported.
// If none is tracked yet, the first path of the group (sorted) keeps its name.
func CollisionProblems(groups [][]string, tracked func(string) bool) []Problem {
	var ps []Problem
	for _, g := range groups {
		keep := g[0]
		for _, p := range g {
			if tracked != nil && tracked(p) {
				keep = p
				break
			}
		}
		for _, p := range g {
			if p != keep {
				ps = append(ps, Problem{Path: p, Code: CaseCollision, Detail: keep})
			}
		}
	}
	return ps
}
