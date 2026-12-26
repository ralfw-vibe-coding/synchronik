package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Status values of a repository (requirement F16).
const (
	Synced           = "synced"
	Pending          = "pending"           // changes wait for the quiet time or for a file to be closed
	Problem          = "problem"           // something needs user attention, sync continues for the rest
	Conflict         = "conflict"          // conflicted copies exist or a conflict could not be handled
	Offline          = "offline"           // server not reachable
	Paused           = "paused"            // paused by user or by synk (e.g. not on the sync branch)
	Busy             = "busy"              // another git operation is in progress, try later
	HistoryRewritten = "history_rewritten" // remote history was rewritten, sync halted (I6)
	Error            = "error"
	Unknown          = "unknown" // no pass has run yet
)

// Message is a structured, translatable message (N6): a stable code plus parameters.
type Message struct {
	Code   string `json:"code"`
	Path   string `json:"path,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Params carry further parameters, e.g. cause, by and at of a conflicted copy (F34).
	Params map[string]string `json:"params,omitempty"`
}

// Result is the outcome of one sync pass.
type Result struct {
	Repo     string    `json:"repo"`
	Status   string    `json:"status"`
	Time     time.Time `json:"time"`
	Head     string    `json:"head,omitempty"`
	Messages []Message `json:"messages,omitempty"`
	ReadOnly bool      `json:"read_only,omitempty"` // the account may only read (F14); set by Status, not stored
}

// Save writes the result to dir/status.json.
func Save(dir string, r Result) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "status.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "status.json"))
}

// Load reads the last result from dir/status.json.
func Load(dir string) (Result, error) {
	var r Result
	b, err := os.ReadFile(filepath.Join(dir, "status.json"))
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(b, &r)
	return r, err
}
