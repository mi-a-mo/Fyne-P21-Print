package templates

import (
	"encoding/json"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dirOverride = t.TempDir()
	defer func() { dirOverride = "" }()

	if err := Save("Spice jar: Basil?", &Template{
		Mode: ModeText, LabelSize: "14x40mm", Density: 9, Copies: 2,
		Text: &TextSettings{Text: "Basil {{date}}", Font: "Go Bold", FontSize: 30, Vertical: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := Save("design", &Template{Mode: ModeDesigner, Design: json.RawMessage(`{"format":"x"}`)}); err != nil {
		t.Fatal(err)
	}
	names, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "design" || names[1] != "Spice jar- Basil-" {
		t.Fatalf("names = %q", names)
	}
	got, err := Load("Spice jar: Basil?")
	if err != nil {
		t.Fatal(err)
	}
	if got.Text.Text != "Basil {{date}}" || got.Text.Font != "Go Bold" || !got.Text.Vertical || got.Copies != 2 {
		t.Errorf("loaded %+v / %+v", got, got.Text)
	}
	if !Exists("design") {
		t.Error("Exists(design) = false")
	}
	if err := Delete("design"); err != nil {
		t.Fatal(err)
	}
	if Exists("design") {
		t.Error("still exists after delete")
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{"  ..": "", "a/b": "a-b", " Leftovers ": "Leftovers", "x.": "x"} {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
	if err := Save("..", &Template{Mode: ModeText}); err == nil {
		t.Error("expected error for empty name")
	}
}
