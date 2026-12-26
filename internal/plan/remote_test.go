package plan

import "testing"

func TestClassifyRemoteError(t *testing.T) {
	cases := map[string]string{
		"remote: You are not allowed to push code to this project.\nfatal: unable to access 'https://gitlab.com/x.git/': The requested URL returned error: 403": RemotePushDenied,
		"remote: GitLab: You are not allowed to push code to protected branches on this project.":                                                               RemotePushDenied,
		"remote: HTTP Basic: Access denied.\nfatal: Authentication failed for 'https://gitlab.com/x.git/'":                                                      RemoteAuthFailed,
		"fatal: could not read Username for 'https://gitlab.com': terminal prompts disabled":                                                                    RemoteAuthFailed,
		"fatal: unable to access 'https://gitlab.com/x.git/': Could not resolve host: gitlab.com":                                                               RemoteUnreachable,
	}
	for in, want := range cases {
		if got := ClassifyRemoteError(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

func TestCredentialHelper(t *testing.T) {
	if got := CredentialHelper("/Apps/My synk/synk", "it's"); got != `!'/Apps/My synk/synk' --profile 'it'\''s' credential` {
		t.Error(got)
	}
}
