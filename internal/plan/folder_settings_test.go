package plan

import "testing"

func TestParseSetting(t *testing.T) {
	for _, c := range []struct{ name, in, key, want string }{
		{"quiet_time", "90", "synk.quietTime", "1m30s"},
		{"quiet_time", "0", "synk.quietTime", "0s"},
		{"interval", "2m", "synk.interval", "2m0s"},
		{"delete_threshold", "0", "synk.deleteThreshold", "0"},
		{"notify", "deleted,added", "synk.notify", "added,deleted"},
		{"notify", "none", "synk.notify", "none"},
	} {
		k, v, err := ParseSetting(c.name, c.in)
		if err != nil || k != c.key || v != c.want {
			t.Errorf("%s=%s: %q %q %v", c.name, c.in, k, v, err)
		}
	}
	for _, c := range [][2]string{{"interval", "1s"}, {"quiet_time", "-5"}, {"delete_threshold", "x"}, {"notify", "everything"}, {"color", "red"}} {
		if _, _, err := ParseSetting(c[0], c[1]); err == nil {
			t.Errorf("%s=%s accepted", c[0], c[1])
		}
	}
}

func TestEffectiveSettingsDefaults(t *testing.T) {
	s := EffectiveSettings(func(string) string { return "" })
	if s.QuietTime != "2m0s" || s.Interval != "1m0s" || s.DeleteThreshold != 50 || s.Notify != "none" {
		t.Errorf("%+v", s)
	}
}
