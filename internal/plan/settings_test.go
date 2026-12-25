package plan

import (
	"reflect"
	"testing"
)

func TestParseSize(t *testing.T) {
	ok := map[string]int64{"25MB": 25e6, "25 mb": 25e6, "1.5GB": 15e8, "500KB": 5e5, "25MiB": 25 << 20, "1024": 1024, "100B": 100}
	for in, want := range ok {
		if got, err := ParseSize(in); err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "MB", "-5MB", "25XB", "0"} {
		if _, err := ParseSize(in); err == nil {
			t.Errorf("ParseSize(%q) should fail", in)
		}
	}
}

func TestFormatSize(t *testing.T) {
	for n, want := range map[int64]string{25e6: "25 MB", 15e8: "1.5 GB", 512: "512 B", 2000: "2 KB", 130_400_000: "130.4 MB"} {
		if got := FormatSize(n); got != want {
			t.Errorf("FormatSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestParseRepoSettings(t *testing.T) {
	cases := map[string]int64{
		``:                         DefaultMaxFileSize,
		`{}`:                       DefaultMaxFileSize,
		`{"maxFileSize": "25MB"}`:  25e6,
		`{"maxFileSize": 1000000}`: 1e6,
	}
	for in, want := range cases {
		s, err := ParseRepoSettings([]byte(in))
		if err != nil || s.MaxFileSize != want {
			t.Errorf("%s: %d, %v", in, s.MaxFileSize, err)
		}
	}
	for _, in := range []string{`{`, `{"maxFileSize": "viel"}`, `{"maxFileSize": true}`} {
		s, err := ParseRepoSettings([]byte(in))
		if err == nil || s.MaxFileSize != DefaultMaxFileSize {
			t.Errorf("%s: want error and default, got %d, %v", in, s.MaxFileSize, err)
		}
	}
}

func TestSettingsChanges(t *testing.T) {
	got := SettingsChanges(RepoSettings{25e6}, RepoSettings{1e9})
	if !reflect.DeepEqual(got, []string{"maxFileSize: 25 MB -> 1 GB"}) {
		t.Errorf("got %v", got)
	}
	if SettingsChanges(RepoSettings{1}, RepoSettings{1}) != nil {
		t.Error("no change expected")
	}
}
