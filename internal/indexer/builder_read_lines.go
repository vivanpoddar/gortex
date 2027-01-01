package indexer

import "github.com/zzet/gortex/internal/graph"

// builderReadParts are the lines of the carried reads that the layer below
// groups in another way, each an edge, with the row that the line comes from.
type builderReadParts []struct{ part, row *graph.Edge }

// builderAlignReadLines gives every line of a read (graph.MetaReadLines) an edge
// of its own where the two layers don't group the lines of one relation alike: a
// provider that confirms some of the lines splits the row. The rest of the edges
// stay as they are.
func builderAlignReadLines(carried, below []*graph.Edge) (carriedLines, belowLines []*graph.Edge, parts builderReadParts) {
	type relation struct{ from, to string }
	type row struct {
		relation
		line   int
		others any
	}
	rows, lines := make(map[row]struct{}), make(map[relation]bool)
	for _, e := range below {
		if e != nil && e.Kind == graph.EdgeReads {
			of := relation{e.From, e.To}
			rows[row{of, e.Line, e.Meta[graph.MetaReadLines]}] = struct{}{}
			lines[of] = lines[of] || graph.HasReadLines(e)
		}
	}
	apart := make(map[relation]bool)
	for _, e := range carried {
		if e == nil || e.Kind != graph.EdgeReads {
			continue
		}
		of := relation{e.From, e.To}
		some, known := lines[of]
		if _, same := rows[row{of, e.Line, e.Meta[graph.MetaReadLines]}]; known && !same && (some || graph.HasReadLines(e)) {
			apart[of] = true
		}
	}
	if len(apart) == 0 {
		return carried, below, nil
	}
	split := func(edges []*graph.Edge, each func(part, row *graph.Edge)) (out []*graph.Edge) {
		for _, e := range edges {
			if e == nil || e.Kind != graph.EdgeReads || !graph.HasReadLines(e) || !apart[relation{e.From, e.To}] {
				out = append(out, e)
				continue
			}
			for _, part := range graph.ExpandReads([]*graph.Edge{e}) {
				out = append(out, part)
				each(part, e)
			}
		}
		return out
	}
	carriedLines = split(carried, func(part, row *graph.Edge) {
		parts = append(parts, struct{ part, row *graph.Edge }{part, row})
	})
	return carriedLines, split(below, func(_, _ *graph.Edge) {}), parts
}

// restate puts the stored rows in the place of their parts: a row that was split
// goes, and its parts that nothing replaces are added.
func (p builderReadParts) restate(replaced, added []*graph.Edge) ([]*graph.Edge, []*graph.Edge) {
	if len(p) == 0 {
		return replaced, added
	}
	gone := make(map[*graph.Edge]bool, len(replaced))
	for _, e := range replaced {
		gone[e] = true
	}
	rows := make(map[*graph.Edge]bool)
	for _, of := range p {
		if !gone[of.part] {
			added = append(added, of.part)
		}
		delete(gone, of.part)
		rows[of.row] = true
	}
	var out []*graph.Edge
	for _, e := range replaced {
		if gone[e] {
			out = append(out, e)
		}
	}
	for row := range rows {
		out = append(out, row)
	}
	return out, added
}
