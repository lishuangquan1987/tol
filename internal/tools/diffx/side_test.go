package diffx

import (
	"strings"
	"testing"
)

func joinParts(parts []InlinePart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

func checkSideRowsRoundTrip(t *testing.T, a, b string, rows []SideRow) {
	t.Helper()
	var left, right []string
	for _, row := range rows {
		if row.Left.Present {
			left = append(left, func() string {
				if row.Left.Parts != nil {
					if got := joinParts(row.Left.Parts); got != row.Left.Text {
						t.Fatalf("left inline parts %q != cell text %q", got, row.Left.Text)
					}
				}
				return row.Left.Text
			}())
		}
		if row.Right.Present {
			right = append(right, func() string {
				if row.Right.Parts != nil {
					if got := joinParts(row.Right.Parts); got != row.Right.Text {
						t.Fatalf("right inline parts %q != cell text %q", got, row.Right.Text)
					}
				}
				return row.Right.Text
			}())
		}
	}
	if got, want := strings.Join(left, "\n"), strings.ReplaceAll(a, "\r\n", "\n"); got != want {
		t.Fatalf("left round trip = %q, want %q", got, want)
	}
	if got, want := strings.Join(right, "\n"), strings.ReplaceAll(b, "\r\n", "\n"); got != want {
		t.Fatalf("right round trip = %q, want %q", got, want)
	}
}

func TestSideRowsPairsChangedLinesAndNumbers(t *testing.T) {
	a := "alpha\nbeta\ngamma"
	b := "alpha\nBETA\ngamma\ndelta"
	rows := SideRows(Lines(a, b))
	checkSideRowsRoundTrip(t, a, b, rows)
	if len(rows) != 4 {
		t.Fatalf("rows=%d, want 4: %+v", len(rows), rows)
	}

	if r := rows[0]; !r.Left.Present || !r.Right.Present || r.Left.Kind != Equal || r.Left.LineNo != 1 || r.Right.LineNo != 1 {
		t.Fatalf("equal row = %+v", r)
	}
	if r := rows[1]; !r.Left.Present || !r.Right.Present || r.Left.Kind != Del || r.Right.Kind != Add || r.Left.Text != "beta" || r.Right.Text != "BETA" || r.Left.LineNo != 2 || r.Right.LineNo != 2 {
		t.Fatalf("changed row = %+v", r)
	}
	if rows[1].Left.Parts == nil || rows[1].Right.Parts == nil {
		t.Fatal("paired changed row must have inline parts")
	}
	var hasPart bool
	for _, p := range rows[1].Right.Parts {
		if p.Kind != Equal || p.Text != "" {
			hasPart = true
		}
	}
	if !hasPart {
		t.Fatalf("paired row has no highlighted parts: %+v", rows[1].Right.Parts)
	}
	if r := rows[3]; r.Left.Present || !r.Right.Present || r.Right.Kind != Add || r.Right.LineNo != 4 || r.Right.Text != "delta" {
		t.Fatalf("added-only row = %+v", r)
	}
	if r := rows[2]; r.Left.LineNo != 3 || r.Right.LineNo != 3 || r.Left.Kind != Equal {
		t.Fatalf("equal row numbers = %+v", r)
	}
}

func TestSideRowsEmptyAndOnlyOneSide(t *testing.T) {
	rows := SideRows(Lines("", "x\ny"))
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	for i, r := range rows {
		if r.Left.Present || !r.Right.Present || r.Right.Kind != Add || r.Right.LineNo != i+1 || r.Right.Text != []string{"x", "y"}[i] {
			t.Fatalf("add-only row %d = %+v", i, r)
		}
	}
	rows = SideRows(Lines("x\ny", ""))
	for i, r := range rows {
		if !r.Left.Present || r.Right.Present || r.Left.Kind != Del || r.Left.LineNo != i+1 {
			t.Fatalf("del-only row %d = %+v", i, r)
		}
	}
}

func TestSideRowsReconstructionForLopsidedBlock(t *testing.T) {
	a := "keep\none\ntwo\nthree\nend"
	b := "keep\nEND?\nnew one\nnew two\nnew three\nnew four\nend"
	lines, _ := LinesGuardOpt(a, b, Options{}, DefaultLimit())
	rows := SideRows(lines)
	checkSideRowsRoundTrip(t, a, b, rows)
	for i, row := range rows {
		if !row.Left.Present && !row.Right.Present {
			t.Fatalf("row %d is empty on both sides", i)
		}
	}
}

func TestSideRowsSkipsInlineWorkForOverlongPairedLine(t *testing.T) {
	left := strings.Repeat("a", sideInlineMaxPairBytes/2) + "X"
	right := strings.Repeat("a", sideInlineMaxPairBytes/2) + "Y"
	rows := SideRows(Lines(left, right))
	checkSideRowsRoundTrip(t, left, right, rows)
	if len(rows) != 1 {
		t.Fatalf("rows=%d, want 1", len(rows))
	}
	if rows[0].Left.Parts != nil || rows[0].Right.Parts != nil {
		t.Fatal("overlong paired line should rely on whole-line color, not unguarded word diff")
	}
	if rows[0].Left.Kind != Del || rows[0].Right.Kind != Add {
		t.Fatalf("kinds = %q / %q", rows[0].Left.Kind, rows[0].Right.Kind)
	}
}

func TestSideRowsKeepsBothOriginalTextsForIgnoredEqualLines(t *testing.T) {
	a := "Hello  World\nfoo   bar\nSame"
	b := "hello world\nfoo bar\nSame"
	rows := SideRows(LinesOpt(a, b, Options{IgnoreCase: true, IgnoreSpace: true}))
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	wantLeft := []string{"Hello  World", "foo   bar", "Same"}
	wantRight := []string{"hello world", "foo bar", "Same"}
	for i, row := range rows {
		if row.Left.Kind != Equal || row.Right.Kind != Equal {
			t.Fatalf("row %d kinds = %q/%q, want Equal", i, row.Left.Kind, row.Right.Kind)
		}
		if row.Left.Text != wantLeft[i] || row.Right.Text != wantRight[i] {
			t.Fatalf("row %d texts = %q/%q, want %q/%q (must preserve raw text on each side)", i, row.Left.Text, row.Right.Text, wantLeft[i], wantRight[i])
		}
	}
}
