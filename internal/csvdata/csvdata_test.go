package csvdata

import "testing"

func TestParseExcelStyle(t *testing.T) {
	data := []byte("\xef\xbb\xbfName, Qty ,,Name\r\nBasil,3,x,dup\r\n\r\n,,,\r\n\"Thyme, dried\",12\r\n")
	tb, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	wantH := []string{"Name", "Qty", "Column 3", "Name 2"}
	for i, h := range wantH {
		if tb.Headers[i] != h {
			t.Errorf("header %d = %q, want %q", i, tb.Headers[i], h)
		}
	}
	if len(tb.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(tb.Rows))
	}
	if tb.Rows[0]["Name"] != "Basil" || tb.Rows[0]["Name 2"] != "dup" {
		t.Errorf("row 0 = %v", tb.Rows[0])
	}
	if tb.Rows[1]["Name"] != "Thyme, dried" || tb.Rows[1]["Qty"] != "12" || tb.Rows[1]["Name 2"] != "" {
		t.Errorf("row 1 = %v", tb.Rows[1])
	}
}

func TestSemicolonAndTab(t *testing.T) {
	for _, data := range []string{"a;b\n1;2\n", "a\tb\n1\t2\n"} {
		tb, err := Parse([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if tb.Rows[0]["b"] != "2" {
			t.Errorf("%q: got %v", data, tb.Rows[0])
		}
	}
}

func TestErrors(t *testing.T) {
	for _, data := range []string{"", "   \n", "only,header\n"} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%q: expected error", data)
		}
	}
}
