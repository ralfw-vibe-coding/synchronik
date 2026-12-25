package state

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// LogName is the technical log of a repository, in English (architecture 7).
const LogName = "synk.log"

// maxLogSize is the size at which the log is rotated: synk.log becomes synk.log.1.
const maxLogSize = 1 << 20

// String renders a message on one line: "code: path: detail (k=v, …)".
func (m Message) String() string {
	parts := []string{m.Code}
	if m.Path != "" {
		parts = append(parts, m.Path)
	}
	if d := strings.TrimSpace(m.Detail); d != "" {
		parts = append(parts, strings.ReplaceAll(d, "\n", " / "))
	}
	s := strings.Join(parts, ": ")
	if len(m.Params) > 0 {
		keys := make([]string, 0, len(m.Params))
		for k := range m.Params {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var kv []string
		for _, k := range keys {
			kv = append(kv, k+"="+m.Params[k])
		}
		s += " (" + strings.Join(kv, ", ") + ")"
	}
	return s
}

// Same reports whether two results say the same: status, head and messages.
// Times are ignored, so a log only grows when something happens.
func Same(a, b Result) bool {
	if a.Status != b.Status || a.Head != b.Head || len(a.Messages) != len(b.Messages) {
		return false
	}
	for i := range a.Messages {
		if a.Messages[i].String() != b.Messages[i].String() {
			return false
		}
	}
	return true
}

// AppendLog writes a result to the log in dir, rotating it when it gets too big.
func AppendLog(dir string, r Result) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, LogName)
	if fi, err := os.Stat(p); err == nil && fi.Size() > maxLogSize {
		if err := os.Rename(p, p+".1"); err != nil {
			return err
		}
	}
	var b strings.Builder
	head := ""
	if len(r.Head) >= 7 {
		head = " " + r.Head[:7]
	}
	fmt.Fprintf(&b, "%s %s%s\n", r.Time.Format(time.RFC3339), r.Status, head)
	for _, m := range r.Messages {
		fmt.Fprintf(&b, "    %s\n", m.String())
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(b.String())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
