package backup

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestIndexSQLDump(t *testing.T) {
	long := strings.Repeat("x", 3<<20) // longer than the read buffer
	dump := `\restrict abc
SET statement_timeout = 0;
CREATE FUNCTION public.evil() RETURNS void LANGUAGE sql AS $$ SELECT 1 $$;
COPY public.tags (id, "from", "odd "", name") FROM stdin;
a	\\.	x
b	COPY public.users (id) FROM stdin;	` + long + `
\.

COPY public.river_job (id) FROM stdin;
1
\.

COPY public.bun_migrations (id, name) FROM stdin;
1	x
\.

COPY public.empty (id) FROM stdin;
\.

SELECT pg_catalog.setval('public.river_job_id_seq', 4711, true);
SELECT pg_catalog.setval('public.bun_migrations_id_seq', 3, true);
SELECT pg_catalog.setval('public.other_seq', 1, false);
`
	path := filepath.Join(t.TempDir(), sqlDumpFile)
	if err := os.WriteFile(path, []byte(dump), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := indexSQLDump(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.tables) != 2 || data.tables[0].name != "tags" || data.tables[1].name != "empty" {
		t.Fatalf("tables = %+v, want tags and empty", data.tables)
	}
	tags := data.tables[0]
	if want := []string{"id", "from", `odd ", name`}; !slices.Equal(tags.columns, want) {
		t.Errorf("columns = %q, want %q", tags.columns, want)
	}
	if tags.rows != 2 || data.tables[1].rows != 0 {
		t.Errorf("rows = %d and %d, want 2 and 0", tags.rows, data.tables[1].rows)
	}
	r, err := tags.open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	body, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if want := "a\t\\\\.\tx\nb\tCOPY public.users (id) FROM stdin;\t" + long + "\n"; string(body) != want {
		t.Errorf("rows of tags are %d bytes, want %d: they differ", len(body), len(want))
	}
	want := []ManifestSequence{{Name: "river_job_id_seq", Value: 4711, IsCalled: true}, {Name: "other_seq", Value: 1}}
	if !slices.Equal(data.sequences, want) {
		t.Errorf("sequences = %+v, want %+v", data.sequences, want)
	}
}

// A dump that cannot be read in full is refused, not restored in part.
func TestIndexSQLDump_Refused(t *testing.T) {
	for name, dump := range map[string]string{
		"cut short":             "COPY public.tags (id) FROM stdin;\na\n",
		"no tables":             "SELECT 1;\n",
		"another schema":        "COPY evil.tags (id) FROM stdin;\na\n\\.\n",
		"COPY from a program":   "COPY public.tags (id) FROM PROGRAM 'id';\n",
		"unreadable column":     "COPY public.tags (id, a b) FROM stdin;\n\\.\n",
		"unreadable sequence":   "COPY public.tags (id) FROM stdin;\n\\.\nSELECT pg_catalog.setval('evil.s', 1, true);\n",
		"sequence out of range": "COPY public.tags (id) FROM stdin;\n\\.\nSELECT pg_catalog.setval('public.s', 99999999999999999999, true);\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), sqlDumpFile)
			if err := os.WriteFile(path, []byte(dump), 0o600); err != nil {
				t.Fatal(err)
			}
			if data, err := indexSQLDump(path); err == nil {
				t.Errorf("got %+v, want an error", data)
			}
		})
	}
}

func TestLoadOrder(t *testing.T) {
	order, err := loadOrder([]schemaTable{
		{name: "a", references: []string{"c"}},
		{name: "b", references: []string{"a", "river_job"}}, // not in the backup: no wait
		{name: "c"},
	})
	if err != nil || !slices.Equal(order, []string{"c", "a", "b"}) {
		t.Errorf("order = %v, %v; want c, a, b", order, err)
	}
	if order, err := loadOrder([]schemaTable{
		{name: "a", references: []string{"b"}}, {name: "b", references: []string{"a"}},
	}); err == nil {
		t.Errorf("a cycle gave the order %v, want an error", order)
	}
}

func TestCheckTables(t *testing.T) {
	ok := ManifestTable{Name: "tags", File: "data/tags.copy", Columns: []string{"id"}}
	for name, tables := range map[string][]ManifestTable{
		"none":             nil,
		"twice":            {ok, ok},
		"no columns":       {{Name: "tags", File: "data/tags.copy"}},
		"path in the name": {{Name: "../x", File: "data/../x.copy", Columns: []string{"id"}}},
		"another file":     {{Name: "tags", File: "manifest.json", Columns: []string{"id"}}},
	} {
		if err := (&Manifest{Version: 2, Tables: tables}).checkTables(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := (&Manifest{Version: 2, Tables: []ManifestTable{ok}}).checkTables(); err != nil {
		t.Errorf("a good manifest: %v", err)
	}
}
