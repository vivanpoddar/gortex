package goanalysis

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zzet/gortex/internal/graph"
)

// A read of a field that stands for several lines is confirmed as a whole when
// every line is a use of the field. Otherwise the other lines keep a row of their
// own, whichever part has the first line.
func TestGoUseApplyConfirmsTheLinesOfARead(t *testing.T) {
	const caller, field = "main.go::Use", "main.go::Box.Size"
	for name, open := range useSitesStores() {
		for what, tc := range map[string]struct {
			line   int
			stored string
			rows   [][]int
			exact  []int
		}{
			"all":            {6, "7,9", [][]int{{6, 7, 9}}, []int{6, 7, 9}},
			"first is a use": {6, "7,8", [][]int{{6, 7}, {8}}, []int{6, 7}},
			"first is none":  {8, "9", [][]int{{8}, {9}}, []int{9}},
		} {
			t.Run(name+"/"+what, func(t *testing.T) {
				root := resolvedTempDir(t)
				writeGoMod(t, root, "example.com/reads")
				writeFile(t, root, "main.go", "package main\n\ntype Box struct{ Size int }\n\nfunc Use(b *Box) {\n\t_ = b.Size\n\t_ = b.Size\n\t_ = 1\n\t_ = b.Size\n}\n")
				g := open(t)
				g.AddBatch([]*graph.Node{
					{ID: "main.go::Box", Kind: graph.KindType, Name: "Box", FilePath: "main.go", StartLine: 3, EndLine: 3, Language: "go"},
					{ID: field, Kind: graph.KindField, Name: "Size", FilePath: "main.go", StartLine: 3, EndLine: 3, Language: "go"},
					{ID: caller, Kind: graph.KindFunction, Name: "Use", FilePath: "main.go", StartLine: 5, EndLine: 10, Language: "go"},
				}, []*graph.Edge{{
					From: caller, To: field, Kind: graph.EdgeReads, FilePath: "main.go", Line: tc.line, Confidence: 0.7, ConfidenceLabel: "INFERRED",
					Origin: graph.OriginASTInferred, Meta: map[string]any{graph.MetaReadLines: tc.stored, "receiver_type": "Box"},
				}})
				for range 2 {
					_, err := newTestProvider(t).Enrich(g, root)
					require.NoError(t, err)
					var rows [][]int
					var exact []int
					for _, e := range g.GetOutEdges(caller) {
						if e.To != field || e.Kind != graph.EdgeReads {
							continue
						}
						require.Equal(t, "Box", e.Meta["receiver_type"])
						rows = append(rows, graph.ReadLines(e))
						if e.Confidence == 1 {
							exact = append(exact, graph.ReadLines(e)...)
						}
					}
					require.ElementsMatch(t, tc.rows, rows)
					require.ElementsMatch(t, tc.exact, exact)
				}
			})
		}
	}
}
