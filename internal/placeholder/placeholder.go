// Package placeholder fills {{...}} tags in label text at render/print time.
//
// Supported tags:
//
//	{{date}}             today, MM/DD/YYYY
//	{{time}}             now, h:mm AM
//	{{datetime}}         MM/DD/YYYY h:mm AM
//	{{date+7}}           7 days from today (also -3, +2w, +6mo, +1y)
//	{{date:YYYY-MM-DD}}  custom format (tokens below)
//	{{date+30:MMM D}}    offset and format together
//	{{ColumnName}}       value from the current CSV row (case-insensitive)
//
// Format tokens: YYYY YY MMMM MMM MM M DD D dddd ddd HH H hh h mm ss A a.
// Wrap literal text in [brackets] inside a format, e.g. {{date:[Week of] MMM D}}.
// Unknown tags are left as-is so mistakes are visible on the preview.
package placeholder

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultDate     = "MM/DD/YYYY"
	DefaultTime     = "h:mm A"
	DefaultDateTime = "MM/DD/YYYY h:mm A"
)

var tagRe = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// dateRe matches date|time|datetime, an optional offset and an optional format.
var dateRe = regexp.MustCompile(`(?i)^(datetime|date|time)\s*(?:([+-])\s*(\d+)\s*(d|w|mo|y)?)?\s*(?::(.*))?$`)

// Has reports whether s contains any {{...}} tag.
func Has(s string) bool { return tagRe.MatchString(s) }

// Expand replaces every tag in s. row may be nil.
func Expand(s string, now time.Time, row map[string]string) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	lower := make(map[string]string, len(row))
	for k, v := range row {
		lower[strings.ToLower(strings.TrimSpace(k))] = v
	}
	return tagRe.ReplaceAllStringFunc(s, func(m string) string {
		inner := strings.TrimSpace(tagRe.FindStringSubmatch(m)[1])
		// CSV columns win, so a column literally named "date" still works.
		if v, ok := lower[strings.ToLower(inner)]; ok {
			return v
		}
		if out, ok := expandDate(inner, now); ok {
			return out
		}
		return m
	})
}

func expandDate(tag string, now time.Time) (string, bool) {
	m := dateRe.FindStringSubmatch(tag)
	if m == nil {
		return "", false
	}
	kind := strings.ToLower(m[1])
	t := now
	if m[3] != "" {
		n, err := strconv.Atoi(m[3])
		if err != nil {
			return "", false
		}
		if m[2] == "-" {
			n = -n
		}
		switch strings.ToLower(m[4]) {
		case "", "d":
			t = t.AddDate(0, 0, n)
		case "w":
			t = t.AddDate(0, 0, 7*n)
		case "mo":
			t = t.AddDate(0, n, 0)
		case "y":
			t = t.AddDate(n, 0, 0)
		}
	}
	format := strings.TrimSpace(m[5])
	if format == "" {
		switch kind {
		case "time":
			format = DefaultTime
		case "datetime":
			format = DefaultDateTime
		default:
			format = DefaultDate
		}
	}
	return Format(t, format), true
}

// tokens, longest first so "MMMM" wins over "MM".
var tokens = []string{"YYYY", "YY", "MMMM", "MMM", "MM", "M", "dddd", "ddd", "DD", "D", "HH", "H", "hh", "h", "mm", "ss", "A", "a"}

// Format renders t using the token format described in the package doc.
func Format(t time.Time, format string) string {
	var b strings.Builder
	for i := 0; i < len(format); {
		if format[i] == '[' {
			if end := strings.IndexByte(format[i+1:], ']'); end >= 0 {
				b.WriteString(format[i+1 : i+1+end])
				i += end + 2
				continue
			}
		}
		matched := false
		for _, tok := range tokens {
			if strings.HasPrefix(format[i:], tok) {
				b.WriteString(token(t, tok))
				i += len(tok)
				matched = true
				break
			}
		}
		if !matched {
			b.WriteByte(format[i])
			i++
		}
	}
	return b.String()
}

func token(t time.Time, tok string) string {
	h12 := t.Hour() % 12
	if h12 == 0 {
		h12 = 12
	}
	switch tok {
	case "YYYY":
		return fmt.Sprintf("%04d", t.Year())
	case "YY":
		return fmt.Sprintf("%02d", t.Year()%100)
	case "MMMM":
		return t.Month().String()
	case "MMM":
		return t.Month().String()[:3]
	case "MM":
		return fmt.Sprintf("%02d", int(t.Month()))
	case "M":
		return strconv.Itoa(int(t.Month()))
	case "dddd":
		return t.Weekday().String()
	case "ddd":
		return t.Weekday().String()[:3]
	case "DD":
		return fmt.Sprintf("%02d", t.Day())
	case "D":
		return strconv.Itoa(t.Day())
	case "HH":
		return fmt.Sprintf("%02d", t.Hour())
	case "H":
		return strconv.Itoa(t.Hour())
	case "hh":
		return fmt.Sprintf("%02d", h12)
	case "h":
		return strconv.Itoa(h12)
	case "mm":
		return fmt.Sprintf("%02d", t.Minute())
	case "ss":
		return fmt.Sprintf("%02d", t.Second())
	case "A":
		if t.Hour() < 12 {
			return "AM"
		}
		return "PM"
	case "a":
		if t.Hour() < 12 {
			return "am"
		}
		return "pm"
	}
	return tok
}
