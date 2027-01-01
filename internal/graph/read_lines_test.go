package graph

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadLines(t *testing.T) {
	read := func(to, receiver string, line int) *Edge {
		return &Edge{From: "a.go::f", To: to, Kind: EdgeReads, FilePath: "a.go", Line: line, Meta: map[string]any{"receiver_type": receiver}}
	}
	const size, name = "unresolved::*.Size", "unresolved::*.Name"
	shared := read(size, "Box", 5)
	shared.Meta[MetaSameLineReceivers] = "Crate"
	call := &Edge{From: "a.go::f", To: size, Kind: EdgeCalls, FilePath: "a.go", Line: 3}
	plain := &Edge{From: "a.go::f", To: size, Kind: EdgeReads, FilePath: "a.go", Line: 9}
	all := func() []*Edge {
		return []*Edge{
			read(size, "Box", 12), call, read(size, "Box", 3), read(size, "Crate", 4), read(name, "Box", 3),
			shared, read(size, "Box", 7), plain, read("a.go::Size", "", 1), read("a.go::Size", "", 2),
		}
	}
	lines := func(edges []*Edge) (out [][]int) {
		for _, e := range edges {
			out = append(out, ReadLines(e))
		}
		return out
	}

	got := CompactReads(all())
	require.Equal(t, [][]int{{3, 7, 12}, {3}, {4}, {3}, {5}, {9}, {1}, {2}}, lines(got),
		"only reads of a member that differ in nothing else share a row")
	require.ElementsMatch(t, all(), ExpandReads(got))
	require.Equal(t, lines(got), lines(CompactReads(got)), "a second time changes nothing")

	one := got[1:]
	require.Same(t, &one[0], &ExpandReads(one)[0], "nothing to expand")

	split, rest := SplitReadLines(got[0], func(line int) bool { return line == 7 })
	require.Equal(t, [][]int{{7}, {3, 12}}, lines([]*Edge{split, rest}))
	require.Equal(t, map[string]any{"receiver_type": "Box"}, split.Meta)
	require.Equal(t, []int{3, 7, 12}, ReadLines(got[0]), "the edge itself stays")
	_, rest = SplitReadLines(got[0], func(int) bool { return true })
	require.Nil(t, rest)

	// The lines go together again only where nothing changed one of them.
	open, groups := ExpandReadGroups([]*Edge{got[0], got[1]})
	require.Equal(t, [][]int{{3}, {7}, {12}, {3}}, lines(open))
	open[1].To = "b.go::Box.Size"
	require.Equal(t, [][]int{{3, 12}, {7}, {3}}, lines(groups.Compact(open, nil)))
	require.Equal(t, [][]int{{3}, {7}, {12}, {3}}, lines(groups.Compact(open, func(e *Edge) string { return string(rune(e.Line)) })))
}
