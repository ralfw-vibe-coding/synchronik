package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"synchronik/internal/plan"
)

// cmdSettings shows or changes the settings of folders (git config of each clone).
func cmdSettings(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk settings", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the settings as JSON")
	var set stringList
	fs.Var(&set, "set", "name=value to change (repeatable): "+strings.Join(plan.SettingKeys, ", "))
	if err := fs.Parse(args); err != nil {
		return 2
	}
	for _, s := range set { // check all before changing anything
		name, value, ok := strings.Cut(s, "=")
		if !ok {
			fmt.Fprintf(stderr, "synk: --set %q: use name=value\n", s)
			return 2
		}
		if _, _, err := plan.ParseSetting(name, value); err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 2
		}
	}
	dirs, err := folders(profile, fs.Args())
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	type folder struct {
		Repo string `json:"repo"`
		plan.FolderSettings
	}
	out := []folder{}
	code := 0
	for _, d := range dirs {
		abs, _ := filepath.Abs(d)
		for _, s := range set {
			name, value, _ := strings.Cut(s, "=")
			if err := eng.SetFolderSetting(ctx, abs, name, value); err != nil {
				fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
				code = 1
			}
		}
		fsets, err := eng.FolderSettings(ctx, abs)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
			code = 1
			continue
		}
		out = append(out, folder{Repo: abs, FolderSettings: fsets})
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			return 1
		}
		return code
	}
	for _, f := range out {
		fmt.Fprintf(stdout, "%s\n  quiet_time       %s\n  interval         %s\n  delete_threshold %d\n  notify           %s\n",
			f.Repo, f.QuietTime, f.Interval, f.DeleteThreshold, f.Notify)
	}
	return code
}
