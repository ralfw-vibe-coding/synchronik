package git

import "testing"

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in   string
		want Version
	}{
		{"git version 2.39.5 (Apple Git-154)\n", Version{2, 39, 5}},
		{"git version 2.47.1.windows.2", Version{2, 47, 1}},
		{"git version 2.38", Version{2, 38, 0}},
	}
	for _, c := range cases {
		got, err := ParseVersion(c.in)
		if err != nil {
			t.Fatalf("ParseVersion(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseVersion(%q) = %v, want %v", c.in, got, c.want)
		}
	}
	if _, err := ParseVersion("no version here"); err == nil {
		t.Error("expected error for unparsable input")
	}
}

func TestAtLeast(t *testing.T) {
	cases := []struct {
		v, o Version
		want bool
	}{
		{Version{2, 38, 0}, Version{2, 38, 0}, true},
		{Version{2, 39, 5}, Version{2, 38, 0}, true},
		{Version{2, 37, 9}, Version{2, 38, 0}, false},
		{Version{3, 0, 0}, Version{2, 38, 0}, true},
		{Version{1, 99, 0}, Version{2, 38, 0}, false},
		{Version{2, 38, 1}, Version{2, 38, 2}, false},
	}
	for _, c := range cases {
		if got := c.v.AtLeast(c.o); got != c.want {
			t.Errorf("%v.AtLeast(%v) = %v, want %v", c.v, c.o, got, c.want)
		}
	}
}
