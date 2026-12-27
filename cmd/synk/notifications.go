package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"synchronik/internal/engine"
)

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// cmdNotifications lists the notifications of all folders, newest first, or ignores them.
func cmdNotifications(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk notifications", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the notifications as JSON")
	var ignore stringList
	fs.Var(&ignore, "ignore", "ignore the notification with this id (repeatable)")
	ignoreAll := fs.Bool("ignore-all", false, "ignore all notifications")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dirs, err := folders(profile, fs.Args())
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	code := 0
	if *ignoreAll || len(ignore) > 0 {
		total := 0
		for _, d := range dirs {
			abs, _ := filepath.Abs(d)
			n, err := eng.Ignore(ctx, abs, ignore) // nil ids: all
			if err != nil {
				fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
				code = 1
			}
			total += n
		}
		fmt.Fprintf(stdout, "%d %s ignored\n", total, plural(total, "notification", "notifications"))
		return code
	}
	all := []engine.Notification{}
	for _, d := range dirs {
		abs, _ := filepath.Abs(d)
		list, err := eng.Notifications(ctx, abs)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
			code = 1
			continue
		}
		all = append(all, list...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].ID > all[j].ID })
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(all); err != nil {
			return 1
		}
		return code
	}
	open := 0
	for _, n := range all {
		if !n.Ignored {
			open++
		}
	}
	fmt.Fprintf(stdout, "%d open of %d\n", open, len(all))
	for _, n := range all {
		mark := " "
		if !n.Ignored {
			mark = "*"
		}
		fmt.Fprintf(stdout, "%s %s  %s  %s  %s\n", mark, n.Time.Local().Format("2006-01-02 15:04"), filepath.Base(n.Repo), describeNotice(n), n.ID)
	}
	return code
}

func describeNotice(n engine.Notification) string {
	if n.Kind == "changes" {
		var parts []string
		for _, c := range []struct {
			n    int
			word string
		}{{n.Added, "added"}, {n.Modified, "modified"}, {n.Deleted, "deleted"}} {
			if c.n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", c.n, c.word))
			}
		}
		return n.Author + ": " + strings.Join(parts, ", ")
	}
	s := n.Code
	if n.Path != "" {
		s += " " + n.Path
	}
	if n.Detail != "" {
		s += " (" + n.Detail + ")"
	}
	return s
}
