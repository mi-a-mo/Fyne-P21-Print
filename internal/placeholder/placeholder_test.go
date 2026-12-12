package placeholder

import (
	"testing"
	"time"
)

func TestExpand(t *testing.T) {
	now := time.Date(2026, time.December, 12, 16, 5, 9, 0, time.Local)
	row := map[string]string{"Name": "Basil", " Qty ": "3", "date": "csv-wins"}
	cases := []struct{ in, want string }{
		{"plain", "plain"},
		{"{{time}}", "4:05 PM"},
		{"{{datetime}}", "12/12/2026 4:05 PM"},
		{"Made {{ date+3 }}", "Made 12/15/2026"},
		{"{{DATE-12}}", "11/30/2026"},
		{"{{date+2w:MMM D}}", "Dec 26"},
		{"{{date+1mo:YYYY-MM-DD}}", "2027-01-12"},
		{"{{date+1y:YY}}", "27"},
		{"{{date:dddd, MMMM D}}", "Saturday, December 12"},
		{"{{date:[Week of] MMM D}}", "Week of Dec 12"},
		{"{{time:HH:mm:ss}}", "16:05:09"},
		{"{{name}} x{{QTY}}", "Basil x3"},
		{"{{nope}}", "{{nope}}"},
		{"{{datetime:hh a}}", "04 pm"},
	}
	for _, c := range cases {
		if got := Expand(c.in, now, row); got != c.want {
			t.Errorf("Expand(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := Expand("{{date}}", now, row); got != "csv-wins" {
		t.Errorf("CSV column named date should win, got %q", got)
	}
	if got := Expand("{{date}}", now, nil); got != "12/12/2026" {
		t.Errorf("{{date}} = %q", got)
	}
}

func TestMidnightAndNoon(t *testing.T) {
	mid := time.Date(2026, 1, 1, 0, 7, 0, 0, time.Local)
	noon := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
	if got := Format(mid, "h:mm A"); got != "12:07 AM" {
		t.Errorf("midnight = %q", got)
	}
	if got := Format(noon, "h:mm A"); got != "12:00 PM" {
		t.Errorf("noon = %q", got)
	}
}
