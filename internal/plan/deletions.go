package plan

import (
	"strconv"

	"synchronik/internal/git"
)

// DefaultDeleteThreshold is the number of deleted files from which deletions are held
// back until the user confirms them (F13, I5).
const DefaultDeleteThreshold = 50

// DeleteThreshold parses the configured threshold (git config synk.deleteThreshold).
// Empty or invalid values give the default; 0 or less means "never hold back".
func DeleteThreshold(configured string) int {
	if configured == "" {
		return DefaultDeleteThreshold
	}
	n, err := strconv.Atoi(configured)
	if err != nil {
		return DefaultDeleteThreshold
	}
	return n
}

// SplitDeletions separates real deletions from all other staged changes. Renames and
// moves (status R) are not deletions (A6).
func SplitDeletions(ns []git.NameStatus) (deleted []string, other []git.NameStatus) {
	for _, n := range ns {
		if n.Status == 'D' {
			deleted = append(deleted, n.Path)
		} else {
			other = append(other, n)
		}
	}
	return deleted, other
}

// HoldDeletions decides whether deletions are held back (F13).
func HoldDeletions(count, threshold int) bool {
	return threshold > 0 && count >= threshold
}
