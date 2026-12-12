// Package csvdata reads a spreadsheet export into rows keyed by column name,
// for printing one label per row.
package csvdata

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
)

// Table is a parsed CSV: column names plus one map per data row.
type Table struct {
	Headers []string
	Rows    []map[string]string
}

// Parse reads CSV bytes. The first row is the header. It handles Excel's
// UTF-8 byte-order mark, comma/semicolon/tab delimiters, ragged rows and
// blank lines.
func Parse(data []byte) (*Table, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("the file is empty")
	}

	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = detectDelimiter(data)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	recs, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("couldn't read CSV: %w", err)
	}

	// Drop fully blank rows.
	var kept [][]string
	for _, rec := range recs {
		blank := true
		for _, f := range rec {
			if strings.TrimSpace(f) != "" {
				blank = false
				break
			}
		}
		if !blank {
			kept = append(kept, rec)
		}
	}
	if len(kept) < 2 {
		return nil, errors.New("need a header row plus at least one row of data")
	}

	t := &Table{}
	used := map[string]int{}
	for i, h := range kept[0] {
		h = strings.TrimSpace(h)
		if h == "" {
			h = fmt.Sprintf("Column %d", i+1)
		}
		key := strings.ToLower(h)
		used[key]++
		if used[key] > 1 {
			h = fmt.Sprintf("%s %d", h, used[key])
		}
		t.Headers = append(t.Headers, h)
	}
	for _, rec := range kept[1:] {
		row := make(map[string]string, len(t.Headers))
		for i, h := range t.Headers {
			if i < len(rec) {
				row[h] = strings.TrimSpace(rec[i])
			} else {
				row[h] = ""
			}
		}
		t.Rows = append(t.Rows, row)
	}
	return t, nil
}

// detectDelimiter picks whichever of , ; or tab appears most in the header line.
func detectDelimiter(data []byte) rune {
	line := data
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		line = data[:i]
	}
	best, bestN := ',', bytes.Count(line, []byte(","))
	for _, c := range []rune{';', '\t'} {
		if n := bytes.Count(line, []byte(string(c))); n > bestN {
			best, bestN = c, n
		}
	}
	return best
}
