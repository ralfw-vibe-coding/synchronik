package plan

import (
	"testing"
	"time"
)

func TestConflictTrailerRoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 25, 10, 42, 0, 0, time.FixedZone("CET", 3600))
	in := []ConflictInfo{
		{Copy: "Plan (conflict 2026-12-25 10-45-00 bernd).xlsx", Cause: CauseStaleSave, By: "anna", At: at},
		{Copy: "a b.txt", Cause: CauseConcurrentEdit},
	}
	msg := "synk: merge\n\nSynk-Kind: conflict\n" + in[0].Trailer() + "\n" + in[1].Trailer() + "\nSynk-Host: x\n"
	out := ParseConflictTrailers(msg)
	if len(out) != 2 {
		t.Fatalf("parsed %d trailers", len(out))
	}
	if out[0].Copy != in[0].Copy || out[0].Cause != in[0].Cause || out[0].By != "anna" || !out[0].At.Equal(at) {
		t.Errorf("first: %+v", out[0])
	}
	if out[1].Copy != "a b.txt" || out[1].By != "" || !out[1].At.IsZero() {
		t.Errorf("second: %+v", out[1])
	}
	p := in[0].Params()
	if back := ConflictInfoFromParams(in[0].Copy, p); back.By != "anna" || !back.At.Equal(at) || back.Cause != CauseStaleSave {
		t.Errorf("params round trip: %+v", back)
	}
}
