package plan

import (
	"sort"
	"testing"
)

func TestPairMoves(t *testing.T) {
	deleted := map[string]string{"a.txt": "1", "b.txt": "2", "c.txt": "1", "d.txt": "9"}
	added := map[string]string{"neu/a.txt": "1", "neu/b.txt": "2", "neu/c.txt": "1", "neu/x.txt": "1", "neu/y.txt": ""}
	got := PairMoves(deleted, added)
	want := map[string]string{"neu/a.txt": "a.txt", "neu/b.txt": "b.txt", "neu/c.txt": "c.txt"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s -> %q, want %q", k, got[k], v)
		}
	}
}

func TestApplyMoves(t *testing.T) {
	pairs := map[string]string{"neu/a.txt": "a.txt", "neu/b.txt": "b.txt"}
	// a: new file settled, deletion still in its quiet time -> both go.
	// b: deletion settled, new file still being written -> both wait.
	ready, delta := ApplyMoves([]string{"neu/a.txt", "b.txt", "other.txt"}, pairs)
	sort.Strings(ready)
	if want := []string{"a.txt", "neu/a.txt", "other.txt"}; len(ready) != len(want) || ready[0] != want[0] || ready[1] != want[1] || ready[2] != want[2] {
		t.Errorf("ready %v, want %v", ready, want)
	}
	if delta != 0 { // one fewer waiting (a.txt), one more (b.txt)
		t.Errorf("waiting delta %d", delta)
	}
	if r, d := ApplyMoves(nil, nil); len(r) != 0 || d != 0 {
		t.Errorf("empty: %v %d", r, d)
	}
}
