package plan

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Settings of one folder (this clone), kept in its git config. The names are those of
// "synk settings" and the GUI; Git is where they live.
const (
	SettingQuietTime       = "quiet_time"       // synk.quietTime: wait after the last change before sending
	SettingInterval        = "interval"         // synk.interval: how often to look for changes on the server
	SettingDeleteThreshold = "delete_threshold" // synk.deleteThreshold: hold back deletions from this many files (0: never)
	SettingNotify          = "notify"           // synk.notify: which changes of others are notified
)

// SettingKeys lists the folder settings in display order.
var SettingKeys = []string{SettingQuietTime, SettingInterval, SettingDeleteThreshold, SettingNotify}

var settingGitKeys = map[string]string{
	SettingQuietTime:       "synk.quietTime",
	SettingInterval:        "synk.interval",
	SettingDeleteThreshold: "synk.deleteThreshold",
	SettingNotify:          "synk.notify",
}

// SettingGitKey returns the git config key of a setting.
func SettingGitKey(name string) (string, bool) {
	k, ok := settingGitKeys[name]
	return k, ok
}

// FolderSettings are the effective settings of a folder (defaults where nothing is set).
type FolderSettings struct {
	QuietTime       string `json:"quiet_time"` // Go duration, e.g. "2m0s"
	Interval        string `json:"interval"`
	DeleteThreshold int    `json:"delete_threshold"`
	Notify          string `json:"notify"` // "none" or e.g. "added,deleted"
}

// EffectiveSettings turns the configured values (git config, "" if unset) into what synk uses.
func EffectiveSettings(get func(gitKey string) string) FolderSettings {
	return FolderSettings{
		QuietTime:       QuietTime(get("synk.quietTime")).String(),
		Interval:        SyncInterval(get("synk.interval")).String(),
		DeleteThreshold: DeleteThreshold(get("synk.deleteThreshold")),
		Notify:          FormatNotifyKinds(NotifyKinds(get("synk.notify"))),
	}
}

// ParseSetting checks a value given by the user and returns the git config key and the
// value to store. Durations accept Go syntax ("90s", "2m") or plain seconds ("120").
func ParseSetting(name, value string) (gitKey, stored string, err error) {
	gitKey, ok := SettingGitKey(name)
	if !ok {
		return "", "", fmt.Errorf("unknown setting %q (known: %s)", name, strings.Join(SettingKeys, ", "))
	}
	value = strings.TrimSpace(value)
	switch name {
	case SettingQuietTime, SettingInterval:
		d, err := parseDuration(value)
		if err != nil {
			return "", "", fmt.Errorf("%s: %v", name, err)
		}
		if name == SettingQuietTime && (d < 0 || d > 24*time.Hour) {
			return "", "", fmt.Errorf("%s: between 0s and 24h", name)
		}
		if name == SettingInterval && (d < 5*time.Second || d > 24*time.Hour) {
			return "", "", fmt.Errorf("%s: between 5s and 24h", name)
		}
		return gitKey, d.String(), nil
	case SettingDeleteThreshold:
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return "", "", fmt.Errorf("%s: a number, 0 for never", name)
		}
		return gitKey, strconv.Itoa(n), nil
	case SettingNotify:
		v := strings.ToLower(value)
		if v != "none" && v != "all" {
			for _, k := range strings.Split(v, ",") {
				if k = strings.TrimSpace(k); k != ChangeAdded && k != ChangeModified && k != ChangeDeleted {
					return "", "", fmt.Errorf("%s: none, all, or a list of added, modified, deleted", name)
				}
			}
		}
		return gitKey, FormatNotifyKinds(NotifyKinds(v)), nil
	}
	return "", "", fmt.Errorf("unknown setting %q", name)
}

func parseDuration(s string) (time.Duration, error) {
	if n, err := strconv.Atoi(s); err == nil {
		return time.Duration(n) * time.Second, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("not a duration: %q", s)
	}
	return d, nil
}
