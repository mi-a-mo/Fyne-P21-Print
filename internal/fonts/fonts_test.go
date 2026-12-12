package fonts

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
)

func TestBuiltinAndBundled(t *testing.T) {
	Reload()
	if p := Problems(); len(p) > 0 {
		t.Fatalf("load problems: %v", p)
	}
	names := Names()
	if len(names) < 15 || names[0] != Default {
		t.Fatalf("names = %v", names)
	}
	for _, want := range []string{"Go Bold", "Atkinson Hyperlegible Bold", "Bebas Neue Regular", "Press Start 2P Regular"} {
		if !Has(want) {
			t.Errorf("missing font %q (have %v)", want, names)
		}
	}
	for _, n := range names {
		face, err := Face(n, 20, 203)
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		if adv, ok := face.GlyphAdvance('A'); !ok || adv <= 0 {
			t.Errorf("%s: no glyph for A", n)
		}
		face.Close()
	}
	if Resolve("Nope") != Default {
		t.Error("unknown font should resolve to default")
	}
}

func TestInstall(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux
	t.Setenv("APPDATA", dir)         // Windows
	t.Setenv("HOME", dir)            // macOS
	if _, err := Install("notes.txt", []byte("x")); err == nil {
		t.Error("expected error for non-font file name")
	}
	if _, err := Install("broken.ttf", []byte("not a font")); err == nil {
		t.Error("expected error for broken font")
	}
	names, err := Install("MyBold.ttf", gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || !Has(names[0]) {
		t.Fatalf("installed names = %v", names)
	}
	udir, _ := UserDir()
	if _, err := os.Stat(filepath.Join(udir, "MyBold.ttf")); err != nil {
		t.Error(err)
	}
	// Same family as the built-in, so it gets a numbered name.
	if names[0] != "Go Bold (2)" {
		t.Errorf("duplicate name = %q, want Go Bold (2)", names[0])
	}
}
