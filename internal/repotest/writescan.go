package repotest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// WriteScanner finds the writes to a set of tables in Go source, for a guard
// test that keeps those writes in their owning package: SQL string literals
// (a + concatenation is joined first, with a placeholder for each operand that
// is not a literal) and query-builder write chains that name a table or its
// model. It reads source, not running queries, so it misses a builder chain
// split across variables, a table named through a placeholder, and SQL built
// at run time.
type WriteScanner struct {
	sqlWrite *regexp.Regexp
	tableArg *regexp.Regexp
	models   map[string]bool
}

// NewWriteScanner returns a scanner for writes to tables, whose Bun models
// are the models package types named in models (e.g. "ExternalGame").
func NewWriteScanner(tables, models []string) *WriteScanner {
	quoted := make([]string, len(tables))
	for i, t := range tables {
		quoted[i] = regexp.QuoteMeta(t)
	}
	names := `(?:` + strings.Join(quoted, "|") + `)`
	ms := make(map[string]bool, len(models))
	for _, m := range models {
		ms[m] = true
	}
	return &WriteScanner{
		// The table directly after the keyword, allowing whitespace,
		// newlines, ONLY, TABLE, an optional public. and quotes. TRUNCATE may
		// list other tables first. The (?:"|\b) after the name keeps longer
		// names (games_archive, external_game_id) out.
		sqlWrite: regexp.MustCompile(`(?is)\b(?:` +
			`UPDATE|INSERT\s+INTO|DELETE\s+FROM|MERGE\s+INTO|` +
			`TRUNCATE(?:\s+TABLE)?(?:\s+ONLY)?(?:\s+[\w."]+\s*,)*` +
			`)\s+(?:ONLY\s+)?(?:"?public"?\s*\.\s*)?"?` + names + `(?:"|\b)`),
		tableArg: regexp.MustCompile(`(?i)^\s*(?:"?public"?\s*\.\s*)?"?` + names + `(?:"|\b)`),
		models:   ms,
	}
}

// MatchSQL reports whether sql writes one of the tables.
func (s *WriteScanner) MatchSQL(sql string) bool {
	return s.sqlWrite.MatchString(sql)
}

var builderWriteStarts = map[string]bool{
	"NewUpdate": true, "NewInsert": true, "NewDelete": true, "NewMerge": true, "NewTruncateTable": true,
}

// WritesInFile returns a description of each write to the tables in the Go
// file name, read from src when it is not nil (as go/parser.ParseFile does).
func (s *WriteScanner) WritesInFile(t *testing.T, fset *token.FileSet, name string, src any) []string {
	t.Helper()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	var found []string
	report := func(pos token.Pos, what string) {
		found = append(found, fset.Position(pos).String()+": "+what)
	}

	var inspect func(n ast.Node) bool
	inspect = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			if n.Op != token.ADD {
				return true
			}
			var parts []string
			var others []ast.Expr
			var flatten func(e ast.Expr)
			flatten = func(e ast.Expr) {
				e = ast.Unparen(e)
				if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD {
					flatten(b.X)
					flatten(b.Y)
					return
				}
				if lit, ok := stringLit(e); ok {
					parts = append(parts, lit)
					return
				}
				parts = append(parts, " ? ")
				others = append(others, e)
			}
			flatten(n)
			if sql := strings.Join(parts, ""); s.MatchSQL(sql) {
				report(n.Pos(), "SQL write: "+oneLine(sql))
			}
			for _, e := range others {
				ast.Inspect(e, inspect)
			}
			return false
		case *ast.BasicLit:
			if lit, ok := stringLit(n); ok && s.MatchSQL(lit) {
				report(n.Pos(), "SQL write: "+oneLine(lit))
			}
		case *ast.CallExpr:
			if what, ok := s.builderWrite(n); ok {
				report(n.Pos(), what)
				// The inner calls of the chain are the same write.
				for _, a := range n.Args {
					ast.Inspect(a, inspect)
				}
				return false
			}
		}
		return true
	}
	ast.Inspect(f, inspect)
	return found
}

// builderWrite reports whether call is the outermost call of a query-builder
// chain that starts with a write (NewUpdate, NewInsert, …) and names one of
// the tables, through Model or a Table argument.
func (s *WriteScanner) builderWrite(call *ast.CallExpr) (string, bool) {
	var start string
	names := false
	for cur := call; cur != nil; {
		sel, ok := cur.Fun.(*ast.SelectorExpr)
		if !ok {
			break
		}
		switch sel.Sel.Name {
		case "Model":
			for _, a := range cur.Args {
				if s.mentionsModel(a) {
					names = true
				}
			}
		case "Table", "TableExpr", "ModelTableExpr":
			if len(cur.Args) > 0 {
				if lit, ok := stringLit(cur.Args[0]); ok && s.tableArg.MatchString(lit) {
					names = true
				}
			}
		}
		if builderWriteStarts[sel.Sel.Name] {
			start = sel.Sel.Name
		}
		inner, _ := ast.Unparen(sel.X).(*ast.CallExpr)
		cur = inner
	}
	if start == "" || !names {
		return "", false
	}
	return "query-builder write: " + start + "() on a guarded table", true
}

func (s *WriteScanner) mentionsModel(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == "models" && s.models[sel.Sel.Name] {
			found = true
		}
		return !found
	})
	return found
}

func stringLit(e ast.Expr) (string, bool) {
	lit, ok := ast.Unparen(e).(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 100 {
		s = s[:100] + "…"
	}
	return s
}
