//go:build !gortex_indexer_sharded || gortex_indexer_shard1

package indexer

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zzet/gortex/internal/graph"
	"github.com/zzet/gortex/internal/query"
	"github.com/zzet/gortex/internal/semantic"
)

const (
	goReadLinesBox = `package p

type Box struct {
	Size int
	Name string
}

func (b *Box) Area() int { return 1 }
`
	goReadLinesCalled = `package p

func take(n, m int) int { return n + m }

func run(f func() int) int { return f() }
`
	goReadLinesUse = `package p

func use(b, c *Box) int {
	n := b.Size
	print(b.Name)
	print(b.Size)
	n = c.Size
	n += take(b.Size, c.Size)
	f := func() int {
		return b.Size
	}
	n += run(b.Area)
	n += run(b.Area) + 1
	return n + b.Size + f()
}

func other(b *Box) int {
	m := b.Size
	return m + b.Size
}
`
)

// A read on several lines shares one row. Every line is still listed, and each
// save leaves what a new index of the same files has, in every kind of link.
func TestGoFieldReadLines(t *testing.T) {
	const field, method = "repo/box.go::Box.Size", "repo/box.go::Box.Area"
	without := func(text, line string) string {
		t.Helper()
		require.Contains(t, text, line)
		return strings.Replace(text, line, "", 1)
	}
	steps := []struct{ name, box, use string }{
		{"new index", goReadLinesBox, goReadLinesUse},
		{"lines move", goReadLinesBox, "// saved\n\n" + goReadLinesUse},
		{"lines move back", goReadLinesBox, goReadLinesUse},
		{"a later read goes", goReadLinesBox, without(goReadLinesUse, "\tprint(b.Size)\n")},
		{"it returns", goReadLinesBox, goReadLinesUse},
		{"the first read goes", goReadLinesBox, strings.Replace(goReadLinesUse, "n := b.Size", "n := 1", 1)},
		{"it returns", goReadLinesBox, goReadLinesUse},
		{"all but one go", goReadLinesBox, "package p\n\nfunc use(b, c *Box) int {\n\treturn b.Size\n}\n"},
		{"they return", goReadLinesBox, goReadLinesUse},
		{"a read of the method goes", goReadLinesBox, without(goReadLinesUse, "\tn += run(b.Area) + 1\n")},
		{"it returns", goReadLinesBox, goReadLinesUse},
		{"the field goes", without(goReadLinesBox, "\tSize int\n"), goReadLinesUse},
		{"a read goes without the field", without(goReadLinesBox, "\tSize int\n"), without(goReadLinesUse, "\tprint(b.Size)\n")},
		{"the field is declared", goReadLinesBox, without(goReadLinesUse, "\tprint(b.Size)\n")},
		{"the read returns", goReadLinesBox, goReadLinesUse},
		{"the file of the field goes", "", goReadLinesUse},
		{"it returns", goReadLinesBox, goReadLinesUse},
		{"the file of the reads goes", goReadLinesBox, ""},
		{"it returns", goReadLinesBox, goReadLinesUse},
		{"both change", "// saved\n" + goReadLinesBox, "// saved\n" + without(goReadLinesUse, "\tprint(b.Size)\n")},
	}
	for name, managers := range map[string]func() []*semantic.Manager{
		"without types": func() []*semantic.Manager { return nil },
		"with types":    func() []*semantic.Manager { return []*semantic.Manager{goTypesManager(t)} },
	} {
		t.Run(name, func(t *testing.T) {
			write := func(root string, step int) (changed []string) {
				for file, text := range map[string]string{"box.go": steps[step].box, "use.go": steps[step].use} {
					path := filepath.Join(root, file)
					if before, err := os.ReadFile(path); err == nil && string(before) == text {
						continue
					}
					changed = append(changed, path)
					if text == "" {
						require.NoError(t, os.RemoveAll(path))
						continue
					}
					writeFile(t, path, text)
				}
				slices.Sort(changed)
				return changed
			}
			newRoot := func() string {
				root := t.TempDir()
				writeFile(t, filepath.Join(root, "go.mod"), "module example.com/p\n\ngo 1.22\n")
				writeFile(t, filepath.Join(root, "called.go"), goReadLinesCalled)
				return root
			}
			root := newRoot()
			write(root, 0)
			mi, store := fnValueSQLiteMultiIndexer(t, root, managers()...)
			for i, step := range steps {
				if i > 0 {
					_, err := mi.IncrementalReindexRepo("repo", write(root, i))
					require.NoError(t, err)
				}
				fieldLines, methodLines := goLinesWith(step.use, ".Size"), goLinesWith(step.use, ".Area")
				if !strings.Contains(step.box, "Size int") {
					fieldLines = nil
				}
				if step.box == "" {
					methodLines = nil
				}
				require.Equal(t, fieldLines, goUsageLines(store, field), "step %d, %s: lines of the field", i, step.name)
				require.Equal(t, methodLines, goUsageLines(store, method), "step %d, %s: lines of the method", i, step.name)

				if name == "with types" {
					continue // a save leaves the type check to a later pass
				}
				clean := newRoot()
				write(clean, i)
				_, want := fnValueSQLiteMultiIndexer(t, clean, managers()...)
				extra, lost := diffRows(goLinks(t, store), goLinks(t, want))
				require.Empty(t, append(extra, lost...), "step %d, %s: %d extra links, then the lost ones", i, step.name, len(extra))
			}
			require.Len(t, goFieldReaders(store, field), 3, "use has a row for the values it takes and one for its other reads")
		})
	}
}

// goLinks renders the ends, the kind and the line of every link and of the
// facts kept of them. It leaves out accesses_field, which a field that is
// declared after its reads doesn't get.
func goLinks(t *testing.T, store graph.Store) (links []string) {
	for _, e := range graph.ExpandReads(store.AllEdges()) {
		if e.Kind == graph.EdgeAccessesField {
			continue
		}
		links = append(links, fmt.Sprintf("%s %s -> %s %s:%d %v %v", e.Kind, e.From, e.To, e.FilePath, e.Line, e.Meta["receiver_type"], e.Meta["arg_position"]))
	}
	facts, err := store.(graph.RefFactsReader).LoadRefFactsByFiles("repo", nil)
	require.NoError(t, err)
	for _, f := range facts {
		links = append(links, fmt.Sprintf("fact: %s %s -> %s %s:%d", f.Kind, f.FromID, f.ToID, f.FilePath, f.Line))
	}
	slices.Sort(links)
	return links
}

// goLinesWith returns the numbers of the lines that hold what.
func goLinesWith(text, what string) (lines []int) {
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(line, what) {
			lines = append(lines, i+1)
		}
	}
	return lines
}

// goUsageLines returns the lines of use.go that a caller is told for id.
func goUsageLines(store graph.Store, id string) (lines []int) {
	for _, e := range query.NewEngine(store).FindUsages(id).Edges {
		if e.FilePath == "repo/use.go" {
			lines = append(lines, e.Line)
		}
	}
	slices.Sort(lines)
	return slices.Compact(lines)
}
