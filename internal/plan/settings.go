package plan

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// RepoSettingsFile holds settings shared by everyone who works on a repository. It is an
// ordinary file in the repository root, synchronized like any other file.
const RepoSettingsFile = ".synchronik.json"

// DefaultMaxFileSize applies when the repository does not set maxFileSize (F10).
const DefaultMaxFileSize int64 = 100 * 1000 * 1000

// RepoSettings are the shared settings of a repository.
type RepoSettings struct {
	MaxFileSize int64 // bytes; files above it are not committed
}

// DefaultRepoSettings are used when the settings file is missing.
func DefaultRepoSettings() RepoSettings { return RepoSettings{MaxFileSize: DefaultMaxFileSize} }

// ParseRepoSettings reads the settings file. Missing values keep their defaults.
// On an error the defaults are returned together with the error.
func ParseRepoSettings(data []byte) (RepoSettings, error) {
	s := DefaultRepoSettings()
	if len(strings.TrimSpace(string(data))) == 0 {
		return s, nil
	}
	var raw struct {
		MaxFileSize json.RawMessage `json:"maxFileSize"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return DefaultRepoSettings(), fmt.Errorf("%s: %v", RepoSettingsFile, err)
	}
	if len(raw.MaxFileSize) > 0 {
		var v any
		_ = json.Unmarshal(raw.MaxFileSize, &v)
		var text string
		switch x := v.(type) {
		case string:
			text = x
		case float64:
			text = strconv.FormatFloat(x, 'f', -1, 64)
		default:
			return DefaultRepoSettings(), fmt.Errorf("%s: maxFileSize must be a size like \"25MB\"", RepoSettingsFile)
		}
		n, err := ParseSize(text)
		if err != nil {
			return DefaultRepoSettings(), fmt.Errorf("%s: maxFileSize: %v", RepoSettingsFile, err)
		}
		s.MaxFileSize = n
	}
	return s, nil
}

var sizeUnits = map[string]int64{
	"": 1, "B": 1,
	"KB": 1000, "MB": 1000 * 1000, "GB": 1000 * 1000 * 1000,
	"KIB": 1 << 10, "MIB": 1 << 20, "GIB": 1 << 30,
}

// ParseSize reads sizes like "25MB", "1.5 GB", "500KB", "25MiB" or plain bytes.
// KB/MB/GB are decimal (as macOS shows sizes), KiB/MiB/GiB binary.
func ParseSize(s string) (int64, error) {
	t := strings.TrimSpace(s)
	i := 0
	for i < len(t) && (t[i] >= '0' && t[i] <= '9' || t[i] == '.') {
		i++
	}
	num, unit := t[:i], strings.ToUpper(strings.TrimSpace(t[i:]))
	mult, ok := sizeUnits[unit]
	f, err := strconv.ParseFloat(num, 64)
	if !ok || err != nil || f <= 0 {
		return 0, fmt.Errorf("invalid size %q (examples: 25MB, 1GB)", s)
	}
	return int64(f * float64(mult)), nil
}

// FormatSize shows a size for people, e.g. "25 MB", "1.5 GB", "512 B".
func FormatSize(n int64) string {
	switch {
	case n >= 1000*1000*1000:
		return trimZero(float64(n)/1e9) + " GB"
	case n >= 1000*1000:
		return trimZero(float64(n)/1e6) + " MB"
	case n >= 1000:
		return trimZero(float64(n)/1e3) + " KB"
	}
	return strconv.FormatInt(n, 10) + " B"
}

func trimZero(f float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(f, 'f', 1, 64), ".0")
}

// SettingsChanges describes what changed between two versions of the shared settings,
// e.g. "maxFileSize: 25 MB -> 1 GB".
func SettingsChanges(old, new RepoSettings) []string {
	var ch []string
	if old.MaxFileSize != new.MaxFileSize {
		ch = append(ch, fmt.Sprintf("maxFileSize: %s -> %s", FormatSize(old.MaxFileSize), FormatSize(new.MaxFileSize)))
	}
	return ch
}
