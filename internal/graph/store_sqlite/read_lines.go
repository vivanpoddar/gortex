package store_sqlite

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"modernc.org/sqlite"

	"github.com/zzet/gortex/internal/graph"
)

// edgeLinesFrom joins each edge e with its lines: one, or several for a read
// with graph.MetaReadLines. The function decodes the metadata of those alone.
const edgeLinesFrom = `
    CROSS JOIN json_each(CASE
        WHEN e.kind = 'reads' AND instr(e.meta, CAST('` + graph.MetaReadLines + `' AS BLOB)) > 0 THEN gortex_read_lines(e.line, e.meta)
        ELSE json_array(e.line)
    END) AS at`

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("gortex_read_lines", 2, readLinesSQL)
}

func readLinesSQL(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
	line, ok := args[0].(int64)
	if !ok {
		return nil, fmt.Errorf("unsupported line type %T", args[0])
	}
	blob, ok := args[1].([]byte)
	if !ok {
		return nil, fmt.Errorf("unsupported edge metadata type %T", args[1])
	}
	meta, err := decodeMeta(blob)
	if err != nil {
		return nil, err
	}
	lines, err := json.Marshal(graph.ReadLines(&graph.Edge{Kind: graph.EdgeReads, Line: int(line), Meta: meta}))
	return string(lines), err
}
