package plan

import (
	"testing"
	"time"
)

func TestQuietTime(t *testing.T) {
	for in, want := range map[string]time.Duration{"": 2 * time.Minute, "x": 2 * time.Minute, "-1s": 2 * time.Minute, "0": 0, "30s": 30 * time.Second} {
		if got := QuietTime(in); got != want {
			t.Errorf("QuietTime(%q) = %v, want %v", in, got, want)
		}
	}
	now := time.Now()
	if IsQuiet(now.Add(-time.Minute), now, 2*time.Minute) || !IsQuiet(now.Add(-3*time.Minute), now, 2*time.Minute) || !IsQuiet(now, now, 0) {
		t.Error("IsQuiet")
	}
}

func TestOpenByLockFile(t *testing.T) {
	cases := []struct {
		file     string
		siblings []string
		want     bool
	}{
		{"Bericht.docx", []string{"~$Bericht.docx"}, true},
		{"d/Jahresabschluss.docx", []string{"~$hresabschluss.docx"}, true}, // Word shortens
		{"Tabelle.xlsx", []string{".~lock.Tabelle.xlsx#"}, true},
		{"Bericht.docx", []string{"~$anderes.docx", "Bericht.docx"}, false},
		{"Bericht.docx", []string{"~$t.docx"}, false}, // too short to be this file
		{"a.txt", nil, false},
	}
	for _, c := range cases {
		if got := OpenByLockFile(c.file, c.siblings); got != c.want {
			t.Errorf("OpenByLockFile(%q, %v) = %v", c.file, c.siblings, got)
		}
	}
}

func TestHeldOpen(t *testing.T) {
	cases := []struct {
		procs []string
		want  bool
	}{
		{nil, false},
		{[]string{"QuickLookUIService"}, false},
		{[]string{"ImageThumbnailExtension"}, false},
		{[]string{"mdworker_shared", "com.apple.quicklook.ThumbnailsAgent"}, false},
		{[]string{"QuickLook", "Microsoft Excel"}, true},
		{[]string{"Preview"}, true},
		{[]string{""}, true}, // unknown process (Windows)
		{[]string{"mdsync"}, true},
	}
	for _, c := range cases {
		if got := HeldOpen(c.procs); got != c.want {
			t.Errorf("HeldOpen(%q) = %v, want %v", c.procs, got, c.want)
		}
	}
}
