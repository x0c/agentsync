package agentsync

import (
	"strings"
)

// textEdit replaces base[start:end] with lines. An insertion has start == end.
type textEdit struct {
	start int
	end   int
	lines []string
}

// mergeText performs a line-based three-way merge. It never chooses between
// incompatible overlapping edits: the returned conflict contains both sides
// and the common baseline for explicit review.
func mergeText(base, ours, theirs, oursLabel, theirsLabel string) (string, bool) {
	if ours == theirs {
		return ours, true
	}
	baseLines := splitTextLines(base)
	oursLines := splitTextLines(ours)
	theirsLines := splitTextLines(theirs)
	oursEdits := diffTextEdits(baseLines, oursLines)
	theirsEdits := diffTextEdits(baseLines, theirsLines)

	var out []string
	basePos, oi, ti := 0, 0, 0
	clean := true
	for oi < len(oursEdits) || ti < len(theirsEdits) {
		if oi >= len(oursEdits) {
			out = appendTextEdit(out, baseLines, &basePos, theirsEdits[ti])
			ti++
			continue
		}
		if ti >= len(theirsEdits) {
			out = appendTextEdit(out, baseLines, &basePos, oursEdits[oi])
			oi++
			continue
		}

		oe, te := oursEdits[oi], theirsEdits[ti]
		if !editsOverlap(oe, te) {
			if oe.start < te.start || (oe.start == te.start && oe.start == oe.end) {
				out = appendTextEdit(out, baseLines, &basePos, oe)
				oi++
			} else {
				out = appendTextEdit(out, baseLines, &basePos, te)
				ti++
			}
			continue
		}

		start, end := oe.start, oe.end
		if te.start < start {
			start = te.start
		}
		if te.end > end {
			end = te.end
		}
		oursCluster, theirsCluster := []textEdit{}, []textEdit{}
		for {
			changed := false
			for oi < len(oursEdits) && editOverlapsRange(oursEdits[oi], start, end) {
				e := oursEdits[oi]
				oursCluster = append(oursCluster, e)
				if e.end > end {
					end = e.end
					changed = true
				}
				oi++
			}
			for ti < len(theirsEdits) && editOverlapsRange(theirsEdits[ti], start, end) {
				e := theirsEdits[ti]
				theirsCluster = append(theirsCluster, e)
				if e.end > end {
					end = e.end
					changed = true
				}
				ti++
			}
			if !changed {
				break
			}
		}

		out = append(out, baseLines[basePos:start]...)
		baseSegment := baseLines[start:end]
		oursSegment := applyTextEdits(baseLines, start, end, oursCluster)
		theirsSegment := applyTextEdits(baseLines, start, end, theirsCluster)
		switch {
		case equalTextLines(oursSegment, theirsSegment):
			out = append(out, oursSegment...)
		case equalTextLines(oursSegment, baseSegment):
			out = append(out, theirsSegment...)
		case equalTextLines(theirsSegment, baseSegment):
			out = append(out, oursSegment...)
		default:
			clean = false
			out = append(out, conflictTextLines(baseSegment, oursSegment, theirsSegment, oursLabel, theirsLabel)...)
		}
		basePos = end
	}
	out = append(out, baseLines[basePos:]...)
	return strings.Join(out, ""), clean
}

func appendTextEdit(out, base []string, basePos *int, edit textEdit) []string {
	out = append(out, base[*basePos:edit.start]...)
	out = append(out, edit.lines...)
	*basePos = edit.end
	return out
}

func conflictTextLines(base, ours, theirs []string, oursLabel, theirsLabel string) []string {
	out := []string{"<<<<<<< " + oursLabel + "\n"}
	out = append(out, ours...)
	out = append(out, "||||||| last synced\n")
	out = append(out, base...)
	out = append(out, "=======\n")
	out = append(out, theirs...)
	out = append(out, ">>>>>>> "+theirsLabel+"\n")
	return out
}

func editsOverlap(a, b textEdit) bool {
	aInsert, bInsert := a.start == a.end, b.start == b.end
	switch {
	case aInsert && bInsert:
		return a.start == b.start
	case aInsert:
		return a.start > b.start && a.start < b.end
	case bInsert:
		return b.start > a.start && b.start < a.end
	default:
		return a.start < b.end && b.start < a.end
	}
}

func editOverlapsRange(e textEdit, start, end int) bool {
	return editsOverlap(e, textEdit{start: start, end: end})
}

func applyTextEdits(base []string, start, end int, edits []textEdit) []string {
	out := []string{}
	pos := start
	for _, e := range edits {
		out = append(out, base[pos:e.start]...)
		out = append(out, e.lines...)
		pos = e.end
	}
	return append(out, base[pos:end]...)
}

func equalTextLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func splitTextLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// diffTextEdits computes replacements from base to side using an LCS table.
// Instruction files are small enough for this deterministic, dependency-free
// implementation; no Git executable is required on any supported platform.
func diffTextEdits(base, side []string) []textEdit {
	n, m := len(base), len(side)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if base[i] == side[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}

	var edits []textEdit
	i, j := 0, 0
	for i < n || j < m {
		if i < n && j < m && base[i] == side[j] {
			i++
			j++
			continue
		}
		start, sideStart := i, j
		for i < n || j < m {
			if i < n && j < m && base[i] == side[j] {
				break
			}
			if j >= m || (i < n && lcs[i+1][j] >= lcs[i][j+1]) {
				i++
			} else {
				j++
			}
		}
		edits = append(edits, textEdit{start: start, end: i, lines: append([]string(nil), side[sideStart:j]...)})
	}
	return edits
}
