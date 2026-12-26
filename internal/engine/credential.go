package engine

import (
	"context"
	"strings"

	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// Message codes for read-only folders and server access (step 9).
const (
	MsgAuthFailed           = plan.RemoteAuthFailed // log in again ("synk login")
	MsgPushDenied           = plan.RemotePushDenied // the account may not write to this branch
	MsgReadOnlyLocalChanges = "read_only_local_changes"
	MsgReadOnlyLocalCommits = "read_only_local_commits"
)

// credentialArgs returns "-c" options that make git ask synk (and only synk) for
// credentials, for commands that run before the repository is configured (clone).
func (e Engine) credentialArgs(remote, profile string) []string {
	if e.Exe == "" || !plan.IsHTTPRemote(remote) {
		return nil
	}
	return []string{"-c", "credential.helper=", "-c", "credential.helper=" + plan.CredentialHelper(e.Exe, profile)}
}

// ensureCredentialHelper configures the repository so git gets its credentials from synk:
// an empty entry first clears helpers from the system or global config (e.g. the macOS
// keychain helper), so no other account is used and no dialog appears.
func (e Engine) ensureCredentialHelper(ctx context.Context, dir string, cfg gitConfig) error {
	remote, profile := cfg.get("remote.origin.url"), cfg.get("synk.profile")
	if e.Exe == "" || !plan.IsHTTPRemote(remote) || profile == "" {
		return nil
	}
	want := []string{"", plan.CredentialHelper(e.Exe, profile)}
	out, _ := e.run(ctx, dir, "config", "--local", "--get-all", "credential.helper")
	if out == strings.Join(want, "\n")+"\n" {
		return nil
	}
	if out != "" {
		if _, err := e.run(ctx, dir, "config", "--local", "--unset-all", "credential.helper"); err != nil {
			return err
		}
	}
	for _, v := range want {
		if _, err := e.run(ctx, dir, "config", "--local", "--add", "credential.helper", v); err != nil {
			return err
		}
	}
	return nil
}

// remoteFailure classifies a failed fetch or push (architecture 7): an unreachable server
// is "offline" and resolves itself; missing rights or a rejected login need the user.
func remoteFailure(err error) (status, code string) {
	switch c := plan.ClassifyRemoteError(errText(err)); c {
	case plan.RemoteUnreachable:
		return state.Offline, MsgServerUnreachable
	default:
		return state.Problem, c
	}
}
