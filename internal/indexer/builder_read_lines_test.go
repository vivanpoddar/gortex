//go:build !gortex_indexer_sharded || gortex_indexer_shard1

package indexer

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zzet/gortex/internal/graph"
)

// A layer whose provider confirmed two lines of a read has two rows for it. The
// layer above, which has one, takes the confirmed lines over and keeps the third.
func TestBuilderAlignsTheLinesOfAReadWithTheLayerBelow(t *testing.T) {
	read := func(line int, others string, confidence float64) *graph.Edge {
		e := &graph.Edge{From: "a.go::f", To: "b.go::Box.Size", Kind: graph.EdgeReads, FilePath: "a.go", Line: line, Confidence: confidence}
		if others != "" {
			e.Meta = map[string]any{graph.MetaReadLines: others}
		}
		return e
	}
	row, other := read(4, "7,15", 0), &graph.Edge{From: "a.go::f", To: "b.go::Box.Name", Kind: graph.EdgeReads, FilePath: "a.go", Line: 5}
	below := []*graph.Edge{read(4, "15", 1), read(7, "", 0), other}

	same, _, parts := builderAlignReadLines([]*graph.Edge{row, other}, []*graph.Edge{read(4, "7,15", 1), other})
	require.Equal(t, []*graph.Edge{row, other}, same)
	require.Empty(t, parts)

	carried, belowLines, parts := builderAlignReadLines([]*graph.Edge{row, other}, below)
	require.Len(t, carried, 4)
	require.Len(t, belowLines, 4)
	var replaced, added []*graph.Edge
	for i, e := range carried {
		if e.To == row.To && e.Line != 7 {
			replaced = append(replaced, carried[i])
		}
	}
	for _, e := range belowLines {
		if e.Confidence == 1 {
			added = append(added, e)
		}
	}
	replaced, added = parts.restate(replaced, added)
	require.Equal(t, []*graph.Edge{row}, replaced)
	lines := map[int]float64{}
	for _, e := range added {
		require.False(t, graph.HasReadLines(e))
		lines[e.Line] = e.Confidence
	}
	require.Equal(t, map[int]float64{4: 1, 7: 0, 15: 1}, lines)
}
