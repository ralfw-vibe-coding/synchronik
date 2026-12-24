package plan

import (
	"sort"

	"synchronik/internal/git"
	"synchronik/internal/names"
)

// StageSelection is the result of deciding which local changes to commit.
type StageSelection struct {
	Stage    []string        // paths to stage (including deletions)
	Problems []names.Problem // paths that must not be committed, with reasons
}

// SelectStageable decides which changed paths may be committed (F11).
// changes are from "git status", tracked are all paths currently tracked by git
// (for collision detection), rootLen is the length of the repository's absolute path.
func SelectStageable(changes []git.StatusEntry, tracked []string, rootLen int) StageSelection {
	trackedSet := map[string]bool{} // tracked files and all their parent directories
	for _, p := range tracked {
		trackedSet[p] = true
		for i := len(p) - 1; i > 0; i-- {
			if p[i] == '/' {
				trackedSet[p[:i]] = true
			}
		}
	}

	// Paths that will exist after the commit: tracked minus deleted plus new/changed.
	deleted := map[string]bool{}
	for _, c := range changes {
		if c.X == 'D' || c.Y == 'D' {
			deleted[c.Path] = true
		}
		if c.OrigPath != "" {
			deleted[c.OrigPath] = true
		}
	}
	var future []string
	for _, p := range tracked {
		if !deleted[p] {
			future = append(future, p)
		}
	}
	for _, c := range changes {
		if !deleted[c.Path] && !trackedSet[c.Path] {
			future = append(future, c.Path)
		}
	}

	bad := map[string][]names.Problem{}
	for _, c := range changes {
		if deleted[c.Path] {
			continue // deleting a badly named file is always fine
		}
		if ps := names.Check(c.Path, rootLen); len(ps) > 0 {
			bad[c.Path] = append(bad[c.Path], ps...)
		}
	}
	isTracked := func(p string) bool { return trackedSet[p] }
	for _, p := range names.CollisionProblems(names.Collisions(future), isTracked) {
		bad[p.Path] = append(bad[p.Path], p)
	}

	var sel StageSelection
	for _, c := range changes {
		if ps, ok := bad[c.Path]; ok && !deleted[c.Path] {
			sel.Problems = append(sel.Problems, ps...)
			continue
		}
		sel.Stage = append(sel.Stage, c.Path)
		if c.OrigPath != "" {
			sel.Stage = append(sel.Stage, c.OrigPath)
		}
	}
	// Collision problems on directories (e.g. "projekte") are reported even if no
	// changed path equals the directory itself; files below it are then held back.
	for p, ps := range bad {
		if !isChangedPath(changes, p) {
			sel.Problems = append(sel.Problems, ps...)
			sel.Stage = removeUnder(sel.Stage, p)
		}
	}
	sort.Strings(sel.Stage)
	sort.Slice(sel.Problems, func(i, j int) bool {
		if sel.Problems[i].Path != sel.Problems[j].Path {
			return sel.Problems[i].Path < sel.Problems[j].Path
		}
		return sel.Problems[i].Code < sel.Problems[j].Code
	})
	return sel
}

func isChangedPath(changes []git.StatusEntry, p string) bool {
	for _, c := range changes {
		if c.Path == p {
			return true
		}
	}
	return false
}

func removeUnder(paths []string, dir string) []string {
	out := paths[:0]
	for _, p := range paths {
		if len(p) > len(dir) && p[:len(dir)] == dir && p[len(dir)] == '/' {
			continue
		}
		out = append(out, p)
	}
	return out
}
