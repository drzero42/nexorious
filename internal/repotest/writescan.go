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
// at run time. DeletesOnly and UpdatesOf narrow it to some writes.
type WriteScanner struct {
	sqlWrite *regexp.Regexp
	tableArg *regexp.Regexp
	models   map[string]bool
	starts   map[string]bool
	// setsColumn, when not nil, narrows the scanner to updates that set a
	// column it matches (UpdatesOf).
	setsColumn *regexp.Regexp
	columns    map[string]bool
}

// WriteOption narrows the writes a WriteScanner finds.
type WriteOption func(*writeScope)

type writeScope struct {
	verbs   string
	starts  []string
	columns []string
}

// truncateVerb is TRUNCATE, which may list other tables before the one the
// scanner looks for.
const truncateVerb = `TRUNCATE(?:\s+TABLE)?(?:\s+ONLY)?(?:\s+[\w."]+\s*,)*`

// DeletesOnly narrows the scanner to deletes: DELETE FROM and TRUNCATE, and
// NewDelete and NewTruncateTable chains.
func DeletesOnly() WriteOption {
	return func(w *writeScope) {
		w.verbs = `DELETE\s+FROM|` + truncateVerb
		w.starts = []string{"NewDelete", "NewTruncateTable"}
	}
}

// UpdatesOf narrows the scanner to updates that set one of columns: an UPDATE
// whose SET list assigns one, and a NewUpdate chain that names one in Set,
// SetColumn or Column, or names no column at all (it writes the whole row).
func UpdatesOf(columns ...string) WriteOption {
	return func(w *writeScope) {
		w.verbs = `UPDATE`
		w.starts = []string{"NewUpdate"}
		w.columns = columns
	}
}

// NewWriteScanner returns a scanner for writes to tables, whose Bun models
// are the models package types named in models (e.g. "ExternalGame").
func NewWriteScanner(tables, models []string, opts ...WriteOption) *WriteScanner {
	scope := writeScope{
		verbs: `UPDATE|INSERT\s+INTO|DELETE\s+FROM|MERGE\s+INTO|` +
			truncateVerb,
		starts: []string{"NewUpdate", "NewInsert", "NewDelete", "NewMerge", "NewTruncateTable"},
	}
	for _, o := range opts {
		o(&scope)
	}
	names := alternation(tables)
	ms := make(map[string]bool, len(models))
	for _, m := range models {
		ms[m] = true
	}
	starts := make(map[string]bool, len(scope.starts))
	for _, st := range scope.starts {
		starts[st] = true
	}
	s := &WriteScanner{
		// The table directly after the keyword, allowing whitespace,
		// newlines, ONLY, TABLE, an optional public. and quotes. TRUNCATE may
		// list other tables first. The (?:"|\b) after the name keeps longer
		// names (games_archive, external_game_id) out.
		sqlWrite: regexp.MustCompile(`(?is)\b(?:` + scope.verbs +
			`)\s+(?:ONLY\s+)?(?:"?public"?\s*\.\s*)?"?` + names + `(?:"|\b)`),
		tableArg: regexp.MustCompile(`(?i)^\s*(?:"?public"?\s*\.\s*)?"?` + names + `(?:"|\b)`),
		models:   ms,
		starts:   starts,
	}
	if len(scope.columns) > 0 {
		// An assignment to the column, optionally qualified and quoted.
		s.setsColumn = regexp.MustCompile(`(?i)(?:^|[\s,(])(?:\w+\.)?"?` + alternation(scope.columns) + `"?\s*=`)
		s.columns = make(map[string]bool, len(scope.columns))
		for _, c := range scope.columns {
			s.columns[strings.ToLower(c)] = true
		}
	}
	return s
}

func alternation(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = regexp.QuoteMeta(n)
	}
	return `(?:` + strings.Join(quoted, "|") + `)`
}

// setKeyword starts an UPDATE's SET list.
var setKeyword = regexp.MustCompile(`(?i)\bSET\b`)

// setListEnd ends an UPDATE's SET list.
var setListEnd = regexp.MustCompile(`(?is)\b(?:WHERE|FROM|RETURNING)\b`)

// MatchSQL reports whether sql writes one of the tables.
func (s *WriteScanner) MatchSQL(sql string) bool {
	if s.setsColumn == nil {
		return s.sqlWrite.MatchString(sql)
	}
	for _, loc := range s.sqlWrite.FindAllStringIndex(sql, -1) {
		rest := sql[loc[1]:]
		set := setKeyword.FindStringIndex(rest)
		if set == nil {
			continue
		}
		list := rest[set[1]:]
		if end := setListEnd.FindStringIndex(list); end != nil {
			list = list[:end[0]]
		}
		if s.setsColumn.MatchString(list) {
			return true
		}
	}
	return false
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
			if what, write, chain := s.builderWrite(n); chain {
				if write {
					report(n.Pos(), what)
				}
				// The inner calls of the chain are the same statement.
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
// the tables, through Model or a Table argument (chain), and whether that
// write is one the scanner looks for (write): with UpdatesOf, an update that
// sets only other columns is a chain but not a write.
func (s *WriteScanner) builderWrite(call *ast.CallExpr) (what string, write, chain bool) {
	var start string
	names := false
	namesColumn, columnCalls := false, false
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
		case "Set", "SetColumn", "Column":
			columnCalls = true
			if s.setsColumn != nil && s.namesColumn(sel.Sel.Name, cur.Args) {
				namesColumn = true
			}
		}
		if s.starts[sel.Sel.Name] {
			start = sel.Sel.Name
		}
		inner, _ := ast.Unparen(sel.X).(*ast.CallExpr)
		cur = inner
	}
	if start == "" || !names {
		return "", false, false
	}
	if s.setsColumn != nil && columnCalls && !namesColumn {
		return "", false, true
	}
	return "query-builder write: " + start + "() on a guarded table", true, true
}

// namesColumn reports whether a Set, SetColumn or Column call of an update
// chain names one of the scanner's columns.
func (s *WriteScanner) namesColumn(method string, args []ast.Expr) bool {
	for i, a := range args {
		lit, ok := stringLit(a)
		if !ok {
			continue
		}
		switch method {
		case "Set":
			if i == 0 && s.setsColumn.MatchString(lit) {
				return true
			}
		case "SetColumn":
			if i == 0 && s.columns[strings.ToLower(lit)] {
				return true
			}
		case "Column":
			if s.columns[strings.ToLower(lit)] {
				return true
			}
		}
	}
	return false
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
