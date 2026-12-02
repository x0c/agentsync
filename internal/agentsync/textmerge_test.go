package agentsync

import (
	"strings"
	"testing"
)

func TestMergeTextOneSideAndNonOverlappingEdits(t *testing.T) {
	base := "one\ntwo\nthree\nfour\n"
	tests := []struct {
		name         string
		ours, theirs string
		want         string
	}{
		{name: "canonical only", ours: "one\nTWO\nthree\nfour\n", theirs: base, want: "one\nTWO\nthree\nfour\n"},
		{name: "runtime only", ours: base, theirs: "one\ntwo\nthree\nFOUR\n", want: "one\ntwo\nthree\nFOUR\n"},
		{name: "both separate", ours: "one\nTWO\nthree\nfour\n", theirs: "one\ntwo\nthree\nFOUR\n", want: "one\nTWO\nthree\nFOUR\n"},
		{name: "same edit", ours: "one\nTWO\nthree\nfour\n", theirs: "one\nTWO\nthree\nfour\n", want: "one\nTWO\nthree\nfour\n"},
		{name: "delete and edit", ours: "one\nthree\nfour\n", theirs: "one\ntwo\nthree\nFOUR\n", want: "one\nthree\nFOUR\n"},
		{name: "both insert different places", ours: "zero\n" + base, theirs: base + "five\n", want: "zero\n" + base + "five\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, clean := mergeText(base, tt.ours, tt.theirs, "canonical", "pi")
			if !clean || got != tt.want {
				t.Fatalf("mergeText() clean=%v got=%q want=%q", clean, got, tt.want)
			}
		})
	}
}

func TestMergeTextConflictPreservesBothAndBaseline(t *testing.T) {
	base := "one\ntwo\nthree\n"
	got, clean := mergeText(base, "one\ncanonical\nthree\n", "one\npi\nthree\n", "canonical", "pi")
	if clean {
		t.Fatal("overlapping incompatible edits must conflict")
	}
	for _, want := range []string{"<<<<<<< canonical", "canonical\n", "||||||| last synced", "two\n", "=======", "pi\n", ">>>>>>> pi"} {
		if !strings.Contains(got, want) {
			t.Fatalf("conflict missing %q: %q", want, got)
		}
	}
}

func TestDiffTextEditsRoundTrip(t *testing.T) {
	base := splitTextLines("a\nb\nc\nd\ne\n")
	side := splitTextLines("start\na\nB\nc\ne\nend\n")
	edits := diffTextEdits(base, side)
	got := strings.Join(applyTextEdits(base, 0, len(base), edits), "")
	if got != strings.Join(side, "") {
		t.Fatalf("round trip = %q, want %q (edits %+v)", got, side, edits)
	}
}
