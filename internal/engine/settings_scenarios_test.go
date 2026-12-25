package engine

import (
	"os"
	"strings"
	"testing"

	"synchronik/internal/state"
)

// F10: files above 100 MB (default) are not committed; everything else is synced.
func TestF10_DefaultMaxFileSize(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write("klein.txt", "x")
	a.Write("video.mov", "")
	if err := os.Truncate(a.Path("video.mov"), 101*1000*1000); err != nil { // sparse, fast
		t.Fatal(err)
	}
	r := w.sync(a, state.Problem)
	if !hasMessage(r, MsgFileTooLarge, "video.mov") {
		t.Fatalf("messages %+v", r.Messages)
	}
	if got := a.Git("ls-files"); got != "klein.txt\n" {
		t.Errorf("tracked: %q", got)
	}
	if !a.Exists("video.mov") {
		t.Error("large file must stay local")
	}
}

// The repository sets its own limit in .synchronik.json; a change is reported to everyone.
func TestF10_RepoMaxFileSize(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write(".synchronik.json", `{"maxFileSize": "1KB"}`+"\n")
	w.sync(a, state.Synced)
	r := w.sync(b, state.Synced)
	if !hasMessage(r, MsgRepoSettingsChanged, ".synchronik.json") ||
		!strings.Contains(r.Messages[len(r.Messages)-1].Detail, "maxFileSize: 100 MB -> 1 KB (anna)") {
		t.Fatalf("bernd: messages %+v", r.Messages)
	}

	b.Write("gross.bin", strings.Repeat("x", 2000))
	b.Write("ok.txt", "klein")
	r = w.sync(b, state.Problem)
	var detail string
	for _, m := range r.Messages {
		if m.Code == MsgFileTooLarge && m.Path == "gross.bin" {
			detail = m.Detail
		}
	}
	if detail != "2 KB > 1 KB" {
		t.Errorf("detail %q, messages %+v", detail, r.Messages)
	}
	w.sync(a, state.Synced)
	if a.Exists("gross.bin") || !a.Exists("ok.txt") {
		t.Error("wrong files at anna")
	}

	// A tracked file that grows above the limit is not committed either.
	b.Write("ok.txt", strings.Repeat("y", 5000))
	w.sync(b, state.Problem)
	if a.Read("ok.txt") != "klein" {
		t.Error("unexpected")
	}
	if strings.Contains(b.Git("diff", "--stat", "HEAD"), "ok.txt") == false {
		t.Error("the grown file should still be an uncommitted change")
	}
}

// An invalid settings file is reported; the defaults apply.
func TestRepoSettingsInvalid(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write(".synchronik.json", `{"maxFileSize": "viel"}`)
	w.sync(a, state.Synced) // committed now, effective from the next pass
	r := w.sync(a, state.Problem)
	if !hasMessage(r, MsgRepoSettingsInvalid, ".synchronik.json") {
		t.Errorf("messages %+v", r.Messages)
	}
}
