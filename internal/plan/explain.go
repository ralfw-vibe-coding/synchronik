package plan

import (
	"strings"
	"time"
)

// Causes of conflicted copies (F34, architecture 6.5). They are stable codes: the CLI and
// the GUI turn them into explanations and tips in the user's language.
const (
	CauseConcurrentEdit      = "concurrent_edit"       // both changed the file before seeing the other's version
	CauseStaleSave           = "stale_save"            // saved in a program that still showed the old version (6.3)
	CauseEditedWhileDeferred = "edited_while_deferred" // changed while a newer version waited for the file to be closed
	CauseCaseCollision       = "case_collision"        // names differ only in case or normalization
	CauseFileVsFolder        = "file_vs_folder"        // a file and a folder of the same name
)

// ConflictInfo explains one conflicted copy: why it exists and whose version kept the name.
type ConflictInfo struct {
	Copy  string
	Cause string
	By    string    // author of the version that kept the name, if known
	At    time.Time // time of that version, if known
}

const conflictTrailer = "Synk-Conflict: "

// Trailer renders the commit trailer that records a conflicted copy, so every clone can
// explain it (names cannot contain "|", see names.Check).
func (c ConflictInfo) Trailer() string {
	at := ""
	if !c.At.IsZero() {
		at = c.At.Format(time.RFC3339)
	}
	return conflictTrailer + strings.Join([]string{c.Copy, c.Cause, c.By, at}, " | ")
}

// ParseConflictTrailers reads all Synk-Conflict trailers of a commit message.
func ParseConflictTrailers(msg string) []ConflictInfo {
	var out []ConflictInfo
	for _, line := range strings.Split(msg, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), conflictTrailer)
		if !ok {
			continue
		}
		f := strings.Split(rest, " | ")
		if len(f) < 2 {
			continue
		}
		c := ConflictInfo{Copy: f[0], Cause: f[1]}
		if len(f) > 2 {
			c.By = f[2]
		}
		if len(f) > 3 {
			c.At, _ = time.Parse(time.RFC3339, f[3])
		}
		out = append(out, c)
	}
	return out
}

// Params renders the explanation as message parameters (N6).
func (c ConflictInfo) Params() map[string]string {
	p := map[string]string{"cause": c.Cause}
	if c.By != "" {
		p["by"] = c.By
	}
	if !c.At.IsZero() {
		p["at"] = c.At.Format(time.RFC3339)
	}
	return p
}

// ConflictInfoFromParams is the inverse of Params.
func ConflictInfoFromParams(copyName string, p map[string]string) ConflictInfo {
	c := ConflictInfo{Copy: copyName, Cause: p["cause"], By: p["by"]}
	c.At, _ = time.Parse(time.RFC3339, p["at"])
	return c
}
