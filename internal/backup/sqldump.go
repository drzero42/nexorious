package backup

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Backups of version 1 hold a plain-SQL pg_dump, database.sql. Its rows are the
// same COPY text the new files hold, one block a table:
//
//	COPY public.tags (id, user_id, name) FROM stdin;
//	<rows>
//	\.
//
// indexSQLDump finds the blocks and the sequence values. No statement in the
// file is ever run: the schema comes from the migrations. This file can go once
// the restore window starts after the last release that wrote such backups.
const sqlDumpFile = "database.sql"

var (
	// A quoted name may hold anything but a lone quote; pg_dump leaves the
	// rest unquoted.
	copyLine   = regexp.MustCompile(`^COPY public\.("(?:[^"]|"")+"|[a-z0-9_]+) \((.+)\) FROM stdin;$`)
	columnName = regexp.MustCompile(`^("(?:[^"]|"")+"|[a-z0-9_]+)(?:, |$)`)
	setvalLine = regexp.MustCompile(`^SELECT pg_catalog\.setval\('public\.([a-z0-9_]+)', (\d+), (true|false)\);$`)
)

// indexSQLDump reads the pg_dump at path once and returns the tables and
// sequence values a restore loads. The tables read their rows from the file
// later, so it must stay in place.
func indexSQLDump(path string) (*databaseRows, error) {
	f, err := os.Open(path) //nolint:gosec // database.sql in our own extraction temp dir
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	data := &databaseRows{}
	r := bufio.NewReaderSize(f, 1<<20)
	var offset int64
	var block *tableRows // the block being read; nil outside one
	var start int64
	for {
		line, long, err := readLine(r)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		lineStart := offset
		offset += long
		switch {
		case block != nil && string(line) == "\\.\n":
			from, length := start, lineStart-start
			block.open = func() (io.ReadCloser, error) { return openSection(path, from, length) }
			if !leftOut(block.name) {
				data.tables = append(data.tables, *block)
			}
			block = nil
		case block != nil:
			block.rows++
		case bytes.HasPrefix(line, []byte("COPY ")):
			name, columns, ok := parseCopyLine(strings.TrimSuffix(string(line), "\n"))
			if !ok {
				return nil, fmt.Errorf("%s: cannot read the line %.200q", sqlDumpFile, line)
			}
			block, start = &tableRows{name: name, columns: columns}, offset
		case bytes.HasPrefix(line, []byte("SELECT pg_catalog.setval(")):
			m := setvalLine.FindStringSubmatch(strings.TrimSuffix(string(line), "\n"))
			if m == nil {
				return nil, fmt.Errorf("%s: cannot read the line %.200q", sqlDumpFile, line)
			}
			value, err := strconv.ParseInt(m[2], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("%s: sequence %s: %w", sqlDumpFile, m[1], err)
			}
			if !leftOutSequence(m[1]) {
				data.sequences = append(data.sequences, ManifestSequence{Name: m[1], Value: value, IsCalled: m[3] == "true"})
			}
		}
	}
	if block != nil {
		return nil, fmt.Errorf("%s ends inside the rows of table %s", sqlDumpFile, block.name)
	}
	if len(data.tables) == 0 {
		return nil, fmt.Errorf("%s holds no tables", sqlDumpFile)
	}
	return data, nil
}

// readLine reads one line and returns its beginning, as much as the buffer
// holds, and its full length: a row can be far longer than any line that has to
// be understood.
func readLine(r *bufio.Reader) (line []byte, length int64, err error) {
	line, err = r.ReadSlice('\n')
	length = int64(len(line))
	if errors.Is(err, bufio.ErrBufferFull) {
		line = bytes.Clone(line)
	}
	for errors.Is(err, bufio.ErrBufferFull) {
		var more []byte
		more, err = r.ReadSlice('\n')
		length += int64(len(more))
	}
	if errors.Is(err, io.EOF) && length > 0 {
		err = nil
	}
	return line, length, err
}

func parseCopyLine(line string) (table string, columns []string, ok bool) {
	m := copyLine.FindStringSubmatch(line)
	if m == nil {
		return "", nil, false
	}
	for rest := m[2]; rest != ""; {
		c := columnName.FindStringSubmatch(rest)
		if c == nil {
			return "", nil, false
		}
		columns = append(columns, unquoteIdent(c[1]))
		rest = rest[len(c[0]):]
	}
	return unquoteIdent(m[1]), columns, true
}

func unquoteIdent(s string) string {
	if inner, ok := strings.CutPrefix(s, `"`); ok {
		return strings.ReplaceAll(strings.TrimSuffix(inner, `"`), `""`, `"`)
	}
	return s
}

// openSection opens length bytes of the file at path, from offset from.
func openSection(path string, from, length int64) (io.ReadCloser, error) {
	f, err := os.Open(path) //nolint:gosec // database.sql in our own extraction temp dir
	if err != nil {
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{io.NewSectionReader(f, from, length), f}, nil
}
