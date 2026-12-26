package plan

import "sort"

// Moves: a file that disappears in one place and appears with the same content in
// another was moved (or renamed). Both changes go into the same commit, so git records
// a rename instead of "added" now and "deleted" later, and a large move is not taken
// for a mass deletion (F13): nothing is lost, the content is still in the folder.

// PairMoves pairs deleted files with new files of identical content (same blob id as git
// computes it, i.e. after filters such as LFS). Each file is used at most once; among
// several candidates the pairing is deterministic (sorted by path).
// It returns new path -> deleted path.
func PairMoves(deleted, added map[string]string) map[string]string {
	byOID := map[string][]string{}
	for _, p := range sortedKeys(deleted) {
		byOID[deleted[p]] = append(byOID[deleted[p]], p)
	}
	pairs := map[string]string{}
	for _, p := range sortedKeys(added) {
		oid := added[p]
		if oid == "" || len(byOID[oid]) == 0 {
			continue
		}
		pairs[p] = byOID[oid][0]
		byOID[oid] = byOID[oid][1:]
	}
	return pairs
}

// ApplyMoves makes both halves of each move ready or neither: a move is ready when its
// new file is ready (it has settled), whatever the quiet time of the deleted one says.
// It returns the new ready list and how the number of waiting paths changes.
func ApplyMoves(ready []string, pairs map[string]string) (out []string, waitingDelta int) {
	isReady := map[string]bool{}
	for _, p := range ready {
		isReady[p] = true
	}
	for added, deleted := range pairs {
		switch {
		case isReady[added] && !isReady[deleted]:
			isReady[deleted] = true
			waitingDelta--
		case !isReady[added] && isReady[deleted]:
			isReady[deleted] = false
			waitingDelta++
		}
	}
	for _, p := range ready {
		if isReady[p] {
			out = append(out, p)
		}
	}
	for _, deleted := range pairs {
		if isReady[deleted] && !contains(ready, deleted) {
			out = append(out, deleted)
		}
	}
	return out, waitingDelta
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
