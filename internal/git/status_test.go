package git

import (
	"reflect"
	"testing"
)

func TestParseStatusZ(t *testing.T) {
	out := " M a.txt\x00?? Ordner/neu.md\x00R  neu.docx\x00alt.docx\x00 D weg.pdf\x00"
	got := ParseStatusZ(out)
	want := []StatusEntry{
		{X: ' ', Y: 'M', Path: "a.txt"},
		{X: '?', Y: '?', Path: "Ordner/neu.md"},
		{X: 'R', Y: ' ', Path: "neu.docx", OrigPath: "alt.docx"},
		{X: ' ', Y: 'D', Path: "weg.pdf"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if !got[1].Untracked() || got[0].Untracked() {
		t.Error("Untracked() wrong")
	}
}

func TestParseNameStatusZ(t *testing.T) {
	out := "M\x00a.txt\x00A\x00b.md\x00R100\x00alt.docx\x00neu.docx\x00D\x00weg.pdf\x00"
	got := ParseNameStatusZ(out)
	want := []NameStatus{
		{Status: 'M', Path: "a.txt"},
		{Status: 'A', Path: "b.md"},
		{Status: 'R', Path: "neu.docx", OrigPath: "alt.docx"},
		{Status: 'D', Path: "weg.pdf"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}
