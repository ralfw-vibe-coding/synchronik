package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"synchronik/internal/engine"
	"synchronik/internal/plan"
)

// cmdLog shows the activity of the folders: who changed which files when, newest first.
func cmdLog(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk log", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the entries as JSON")
	limit := fs.Int("limit", 200, "at most this many entries (0: all)")
	since := fs.String("since", "", "only entries after this date (2026-12-24 or RFC 3339)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var o engine.LogOptions
	o.Limit = *limit
	if *since != "" {
		t, err := parseSince(*since)
		if err != nil {
			fmt.Fprintf(stderr, "synk: --since: %v\n", err)
			return 2
		}
		o.Since = t
	}
	dirs, err := folders(profile, fs.Args())
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	var lists [][]plan.ActivityEntry
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		entries, err := eng.Log(ctx, abs, o)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
			code = 1
			continue
		}
		lists = append(lists, entries)
	}
	all := plan.MergeActivity(lists, o.Limit)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(all); err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 1
		}
		return code
	}
	for _, e := range all {
		line := fmt.Sprintf("%s  %-20s %s  %s", e.Time.Local().Format("2006-01-02 15:04"), e.Author, filepath.Base(e.Repo), e.Subject)
		if !e.Pushed {
			line += "  (not yet on the server)"
		}
		fmt.Fprintln(stdout, line)
		for i, f := range e.Files {
			if i == 5 {
				fmt.Fprintf(stdout, "    … and %d more\n", e.FilesTotal-5)
				break
			}
			if f.From != "" {
				fmt.Fprintf(stdout, "    %-8s %s -> %s\n", f.Change, f.From, f.Path)
			} else {
				fmt.Fprintf(stdout, "    %-8s %s\n", f.Change, f.Path)
			}
		}
	}
	return code
}

// parseSince accepts a date (local midnight) or an RFC 3339 time.
func parseSince(s string) (time.Time, error) {
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, s)
}
