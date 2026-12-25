package engine

import (
	"context"
	"strings"

	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// Message codes for shared repository settings (stable, part of the status interface).
const (
	MsgFileTooLarge        = "file_too_large"        // path; detail: "<size> > <limit>"
	MsgRepoSettingsChanged = "repo_settings_changed" // detail: what changed and by whom
	MsgRepoSettingsInvalid = "repo_settings_invalid" // detail: parse error; defaults apply
)

// sharedSettings reads .synchronik.json as committed in rev. Everyone thus applies the
// same settings; local, not yet committed edits take effect once they are committed.
func (e Engine) sharedSettings(ctx context.Context, dir, rev string) (plan.RepoSettings, []state.Message) {
	if rev == "" {
		return plan.DefaultRepoSettings(), nil
	}
	out, err := e.run(ctx, dir, "cat-file", "blob", rev+":"+plan.RepoSettingsFile)
	if err != nil {
		return plan.DefaultRepoSettings(), nil // no settings file
	}
	s, err := plan.ParseRepoSettings([]byte(out))
	if err != nil {
		return s, []state.Message{{Code: MsgRepoSettingsInvalid, Path: plan.RepoSettingsFile, Detail: err.Error()}}
	}
	return s, nil
}

// settingsChangeMessages reports changes of the shared settings between two commits,
// with the author of the change, so a changed limit never goes unnoticed.
func (e Engine) settingsChangeMessages(ctx context.Context, dir, oldHead, newHead string) []state.Message {
	if oldHead == newHead || newHead == "" {
		return nil
	}
	before, _ := e.sharedSettings(ctx, dir, oldHead)
	after, _ := e.sharedSettings(ctx, dir, newHead)
	changes := plan.SettingsChanges(before, after)
	if len(changes) == 0 {
		return nil
	}
	who, _ := e.run(ctx, dir, "log", "-1", "--format=%an", newHead, "--", plan.RepoSettingsFile)
	var msgs []state.Message
	for _, c := range changes {
		if w := strings.TrimSpace(who); w != "" {
			c += " (" + w + ")"
		}
		msgs = append(msgs, state.Message{Code: MsgRepoSettingsChanged, Path: plan.RepoSettingsFile, Detail: c})
	}
	return msgs
}
