package resolver

import (
	"github.com/zzet/gortex/internal/graph"
)

// ownReferenceRows gives each line of a read that turned out to mean a method a
// row of its own. The read had one row for all its lines (graph.MetaReadLines),
// but references have one for each, as calls have: other passes look for the
// reference of a line, and write it. The rows of the other lines are added as
// open reads first, so that all of them go through what follows in the same way.
//
// moves and jobs describe the same edges, which hold their new target already.
func (r *Resolver) ownReferenceRows(moves []graph.EdgeReindex, jobs []reindexJob) ([]graph.EdgeReindex, []reindexJob) {
	var open []*graph.Edge
	rows := make(map[*graph.Edge][]*graph.Edge)
	bound := make(map[*graph.Edge]*graph.Edge)
	for _, move := range moves {
		if !graph.HasReadLines(move.Edge) || move.Edge.Kind == graph.EdgeReads {
			continue
		}
		own := graph.ExpandReads([]*graph.Edge{move.Edge})
		move.Edge.Meta = own[0].Meta
		for _, row := range own[1:] {
			waits := openRead(row, move.OldTo, move.OldKind)
			bound[waits] = row
			rows[move.Edge] = append(rows[move.Edge], waits)
			open = append(open, waits)
		}
	}
	if len(open) == 0 {
		return moves, jobs
	}
	r.graph.AddBatch(nil, open)
	for row, as := range bound {
		*row = *as // the store may hold this very edge, which changes as the others did
	}
	for _, move := range moves[:len(moves):len(moves)] {
		for _, row := range rows[move.Edge] {
			move.Edge = row
			moves = append(moves, move)
		}
	}
	for _, job := range jobs[:len(jobs):len(jobs)] {
		for _, row := range rows[job.edge] {
			job.edge = row
			jobs = append(jobs, job)
		}
	}
	return moves, jobs
}

// ownReferenceJobs is ownReferenceRows for jobs whose edges do not hold their
// new target yet. It changes job and returns those of the other lines, whose
// edges the caller adds to the store.
func ownReferenceJobs(job *reindexJob) []reindexJob {
	if job.kind == graph.EdgeReads || !graph.HasReadLines(job.edge) {
		return nil
	}
	linked := *job.edge
	linked.Meta = job.meta
	own := graph.ExpandReads([]*graph.Edge{&linked})
	job.meta = own[0].Meta
	var jobs []reindexJob
	for _, row := range own[1:] {
		j := *job
		j.meta = row.Meta
		j.edge = openRead(row, job.oldTo, job.oldKind)
		jobs = append(jobs, j)
	}
	return jobs
}

func openRead(row *graph.Edge, to string, kind graph.EdgeKind) *graph.Edge {
	return &graph.Edge{From: row.From, To: to, Kind: kind, FilePath: row.FilePath, Line: row.Line, Meta: row.Meta}
}
