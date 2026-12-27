package plan

import (
	"strings"
	"testing"
	"time"
)

func rec(hash, subject, raw string) string {
	return "\x1e" + hash + "\x1fAnna\x1fanna@x\x1f2026-12-27T10:00:00+01:00\x1f" + subject + "\x1f\x00\n" + raw
}

func rawLine(old, new, status string, paths ...string) string {
	return ":100644 100644 " + old + " " + new + " " + status + "\x00" + strings.Join(paths, "\x00") + "\x00"
}

var (
	b1 = strings.Repeat("1", 40)
	b2 = strings.Repeat("2", 40)
	b3 = strings.Repeat("3", 40)
)

func TestParseVersions(t *testing.T) {
	out := rec("h6", "del", rawLine(b3, zeroOID, "D", "g.txt")) +
		rec("h5", "last", rawLine(b2, b3, "M", "g.txt")) +
		rec("h4", "mv", rawLine(b2, b2, "R100", "f.txt", "g.txt")) +
		rec("h3", "merge brings h2 again", rawLine(b1, b2, "M", "f.txt")) +
		rec("h2", "edit", rawLine(b1, b2, "M", "f.txt")) +
		rec("h1", "add", ":000000 100644 "+zeroOID+" "+b1+" A\x00f.txt\x00")
	vs := ParseVersions(out)
	var got []string
	for _, v := range vs {
		got = append(got, v.Commit+":"+v.Change+":"+v.Path)
	}
	want := "h6:deleted:g.txt h5:modified:g.txt h4:renamed:g.txt h2:modified:f.txt h1:added:f.txt"
	if strings.Join(got, " ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, " "), want)
	}
	if vs[0].Restorable() || !vs[1].Restorable() || vs[2].From != "f.txt" {
		t.Errorf("versions %+v", vs)
	}
	if vs[1].Time.IsZero() || vs[1].Author != "Anna" {
		t.Errorf("meta %+v", vs[1])
	}
	MarkCurrent(vs, b2)
	if !vs[2].Current || vs[3].Current {
		t.Errorf("current should be the newest with blob 2: %+v", vs)
	}
}

func TestParseDeleted(t *testing.T) {
	out := "\x1eh3\x1fBernd\x1f2026-12-27T12:00:00+01:00\x1f\x00\na.txt\x00" +
		"\x1eh2\x1fAnna\x1f2026-12-26T12:00:00+01:00\x1f\x00\na.txt\x00b.txt\x00c.txt\x00"
	got := ParseDeleted(out, map[string]bool{"c.txt": true})
	if len(got) != 2 || got[0].Path != "a.txt" || got[0].Author != "Bernd" || got[1].Path != "b.txt" || got[1].Commit != "h2" {
		t.Errorf("deleted %+v", got)
	}
}

func TestRestoreMessage(t *testing.T) {
	m := RestoreMessage("a/b.docx", time.Date(2026, 12, 1, 9, 5, 0, 0, time.Local))
	if m != "synk: restored a/b.docx (version of 2026-12-01 09:05)" {
		t.Error(m)
	}
}
