package graph

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// A function that reads a field on several lines has one `reads` row for it.
// The row's own line is the first, and Meta[MetaReadLines] lists the others. A
// row per line would say nothing more, and each row costs an entry in every
// index of the store.
//
// Rows share one only if they differ in nothing but the line: their receiver
// type, for example, is the same. Whatever then links one line in another way
// than the rest gives it a row of its own (SplitReadLines).

// MetaReadLines is the edge Meta key of the other lines of a read, separated by
// commas. Code that needs the lines takes them from ReadLines or ExpandReads.
const MetaReadLines = "read_lines"

// ReadLines returns every line that e stands for, its own first.
func ReadLines(e *Edge) []int {
	others, _ := e.Meta[MetaReadLines].(string)
	if others == "" {
		return []int{e.Line}
	}
	lines := make([]int, 1, 2+strings.Count(others, ","))
	lines[0] = e.Line
	for other := range strings.SplitSeq(others, ",") {
		if line, err := strconv.Atoi(other); err == nil {
			lines = append(lines, line)
		}
	}
	return lines
}

// HasReadLines reports whether e stands for more than one line.
func HasReadLines(e *Edge) bool {
	return e != nil && e.Meta[MetaReadLines] != nil
}

// atReadLines returns a copy of e that stands for these lines, which are in
// ascending order.
func atReadLines(e *Edge, lines []int) *Edge {
	c := *e
	c.Line = lines[0]
	c.Meta = maps.Clone(e.Meta)
	if len(lines) > 1 {
		others := make([]string, len(lines)-1)
		for i, line := range lines[1:] {
			others[i] = strconv.Itoa(line)
		}
		if c.Meta == nil {
			c.Meta = make(map[string]any, 1)
		}
		c.Meta[MetaReadLines] = strings.Join(others, ",")
	} else if delete(c.Meta, MetaReadLines); len(c.Meta) == 0 {
		c.Meta = nil
	}
	return &c
}

// ExpandReads returns the edges with one edge for each line. Edges that stand
// for one line are the same pointers, and the slice is the same one if all do.
func ExpandReads(edges []*Edge) []*Edge {
	first := slices.IndexFunc(edges, HasReadLines)
	if first < 0 {
		return edges
	}
	out := append(make([]*Edge, 0, len(edges)+8), edges[:first]...)
	for _, e := range edges[first:] {
		if !HasReadLines(e) {
			out = append(out, e)
			continue
		}
		for _, line := range ReadLines(e) {
			out = append(out, atReadLines(e, []int{line}))
		}
	}
	return out
}

// SplitReadLines divides e's lines into those that satisfy apart and the rest,
// and returns an edge for each part. The edge of a part without lines is nil.
func SplitReadLines(e *Edge, apart func(line int) bool) (split, rest *Edge) {
	var lines [2][]int
	for _, line := range ReadLines(e) {
		part := 1
		if apart(line) {
			part = 0
		}
		lines[part] = append(lines[part], line)
	}
	if len(lines[0]) > 0 {
		split = atReadLines(e, lines[0])
	}
	if len(lines[1]) > 0 {
		rest = atReadLines(e, lines[1])
	}
	return split, rest
}

// CompactReads gives reads of a member (`unresolved::*.name`) that differ in
// nothing but the line one edge. It reuses the slice.
func CompactReads(edges []*Edge) []*Edge {
	return compactReads(edges, func(e *Edge) bool {
		return strings.HasPrefix(e.To, UnresolvedMarker+"*.")
	}, nil)
}

// ReadGroups remembers which edges ExpandReadGroups made.
type ReadGroups map[*Edge]struct{}

// ExpandReadGroups is ExpandReads for code that handles the edges one by one
// and has Compact put them back together.
func ExpandReadGroups(edges []*Edge) ([]*Edge, ReadGroups) {
	if !slices.ContainsFunc(edges, HasReadLines) {
		return edges, nil
	}
	known := make(map[*Edge]struct{}, len(edges))
	for _, e := range edges {
		known[e] = struct{}{}
	}
	out := ExpandReads(edges)
	groups := make(ReadGroups)
	for _, e := range out {
		if _, ok := known[e]; !ok {
			groups[e] = struct{}{}
		}
	}
	return out, groups
}

// Compact gives those of the group's edges one edge that still differ in
// nothing but the line, and for which apart, if not nil, returns the same.
func (g ReadGroups) Compact(edges []*Edge, apart func(*Edge) string) []*Edge {
	if len(g) == 0 {
		return edges
	}
	return compactReads(slices.Clone(edges), func(e *Edge) bool {
		_, ok := g[e]
		return ok && e.Kind == EdgeReads
	}, apart)
}

func compactReads(edges []*Edge, may func(*Edge) bool, apart func(*Edge) string) []*Edge {
	type key struct{ from, to, file, apart string }
	type group struct {
		at    int // in out
		lines []int
	}
	var groups map[key][]*group
	out := edges[:0]
	for _, e := range edges {
		if e == nil || e.Kind != EdgeReads || e.Line <= 0 || e.Meta[MetaSameLineReceivers] != nil || !may(e) {
			out = append(out, e)
			continue
		}
		k := key{from: e.From, to: e.To, file: e.FilePath}
		if apart != nil {
			k.apart = apart(e)
		}
		i := slices.IndexFunc(groups[k], func(g *group) bool { return sameButLine(out[g.at], e) })
		if i >= 0 {
			groups[k][i].lines = append(groups[k][i].lines, e.Line)
			continue
		}
		if groups == nil {
			groups = make(map[key][]*group)
		}
		groups[k] = append(groups[k], &group{at: len(out), lines: []int{e.Line}})
		out = append(out, e)
	}
	for _, same := range groups {
		for _, g := range same {
			if len(g.lines) > 1 {
				slices.Sort(g.lines)
				if g.lines = slices.Compact(g.lines); len(g.lines) > 1 {
					out[g.at] = atReadLines(out[g.at], g.lines)
				}
			}
		}
	}
	clear(edges[len(out):])
	return out
}

// sameButLine reports whether two reads with the same ends and file have
// nothing else that differs but the line.
func sameButLine(a, b *Edge) bool {
	return a.Confidence == b.Confidence && a.ConfidenceLabel == b.ConfidenceLabel && a.Origin == b.Origin &&
		a.Tier == b.Tier && a.CrossRepo == b.CrossRepo && a.Alias == b.Alias &&
		maps.EqualFunc(a.Meta, b.Meta, func(x, y any) bool {
			switch x.(type) {
			case string, bool, int, int64, float64:
				return x == y
			}
			return false
		})
}
