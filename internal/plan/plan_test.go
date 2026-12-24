package plan

import (
	"strings"
	"testing"
)

func TestUpsertManagedBlock_AppendsToEmpty(t *testing.T) {
	block := ManagedBlock([]string{"a"})
	if got := UpsertManagedBlock("", block); got != block {
		t.Fatalf("got %q", got)
	}
}

func TestUpsertManagedBlock_KeepsForeignContentAndIsIdempotent(t *testing.T) {
	existing := "*.psd filter=lfs\n# user rule"
	block := ManagedBlock([]string{"x", "y"})

	once := UpsertManagedBlock(existing, block)
	want := "*.psd filter=lfs\n# user rule\n\n" + block
	if once != want {
		t.Fatalf("first upsert:\n%q\nwant\n%q", once, want)
	}
	if twice := UpsertManagedBlock(once, block); twice != once {
		t.Fatalf("not idempotent:\n%q", twice)
	}
}

func TestUpsertManagedBlock_ReplacesOldBlock(t *testing.T) {
	old := "before\n" + ManagedBlock([]string{"old"}) + "after\n"
	got := UpsertManagedBlock(old, ManagedBlock([]string{"new"}))
	want := "before\n" + ManagedBlock([]string{"new"}) + "after\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCaseInsensitive(t *testing.T) {
	cases := map[string]string{"md": "[mM][dD]", "ps1": "[pP][sS]1", "jsonl": "[jJ][sS][oO][nN][lL]"}
	for in, want := range cases {
		if got := caseInsensitive(in); got != want {
			t.Errorf("caseInsensitive(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAttributesBlock_Shape(t *testing.T) {
	b := AttributesBlock()
	lines := strings.Split(strings.TrimSpace(b), "\n")
	if lines[1] != "* filter=lfs diff=lfs merge=lfs -text" {
		t.Fatalf("first rule must send everything to LFS, got %q", lines[1])
	}
	if !strings.Contains(b, ".gitattributes !filter !diff !merge\n") {
		t.Error(".gitattributes must be excluded from LFS")
	}
}
