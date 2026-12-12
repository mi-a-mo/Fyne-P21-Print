// Package fonts keeps the list of fonts the app can print with: the Go fonts
// that ship inside golang.org/x/image, a small set of open-source fonts
// embedded in the binary (see bundled/ for their licenses), and any
// .ttf/.otf/.ttc files the user drops into their personal fonts folder.
package fonts

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// Default is the font used when none is chosen or the chosen one is missing.
const Default = "Go Regular"

// The whole folder is embedded so the font licenses travel with the fonts.
//
//go:embed bundled
var bundledFS embed.FS

// Source says where a font came from.
type Source int

const (
	Builtin Source = iota // Go fonts compiled into x/image
	Bundled               // open-source fonts embedded in this app
	User                  // files in the user's fonts folder
)

type entry struct {
	name   string
	source Source
	file   string // file name for user fonts
	font   *opentype.Font
}

var (
	mu      sync.RWMutex
	entries []*entry
	byName  map[string]*entry
	loaded  bool
	loadErr []string
)

// UserDir is the folder users can drop their own font files into.
// On Windows: %AppData%\nelko-print\fonts
func UserDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "nelko-print", "fonts"), nil
}

func ensureLoaded() {
	mu.RLock()
	ok := loaded
	mu.RUnlock()
	if !ok {
		Reload()
	}
}

// Reload rescans every font source. Call after the user adds a font.
func Reload() {
	var list []*entry
	seen := map[string]*entry{}
	var problems []string

	add := func(name string, src Source, file string, f *opentype.Font) {
		name = strings.TrimSpace(name)
		if name == "" {
			name = "Unnamed font"
		}
		final := name
		for i := 2; seen[strings.ToLower(final)] != nil; i++ {
			final = fmt.Sprintf("%s (%d)", name, i)
		}
		e := &entry{name: final, source: src, file: file, font: f}
		seen[strings.ToLower(final)] = e
		list = append(list, e)
	}

	builtins := []struct {
		name string
		data []byte
	}{
		{"Go Regular", goregular.TTF},
		{"Go Medium", gomedium.TTF},
		{"Go Bold", gobold.TTF},
		{"Go Italic", goitalic.TTF},
		{"Go Bold Italic", gobolditalic.TTF},
		{"Go Mono", gomono.TTF},
		{"Go Mono Bold", gomonobold.TTF},
		{"Go Smallcaps", gosmallcaps.TTF},
	}
	for _, b := range builtins {
		f, err := opentype.Parse(b.data)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", b.name, err))
			continue
		}
		add(b.name, Builtin, "", f)
	}

	if files, err := bundledFS.ReadDir("bundled"); err == nil {
		for _, de := range files {
			if !strings.HasSuffix(strings.ToLower(de.Name()), ".ttf") {
				continue
			}
			data, err := bundledFS.ReadFile("bundled/" + de.Name())
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", de.Name(), err))
				continue
			}
			faces, err := parseAll(data)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", de.Name(), err))
				continue
			}
			for _, f := range faces {
				add(displayName(f, de.Name()), Bundled, "", f)
			}
		}
	}

	if dir, err := UserDir(); err == nil {
		if files, err := os.ReadDir(dir); err == nil {
			for _, de := range files {
				if de.IsDir() || !IsFontFile(de.Name()) {
					continue
				}
				data, err := os.ReadFile(filepath.Join(dir, de.Name()))
				if err != nil {
					problems = append(problems, fmt.Sprintf("%s: %v", de.Name(), err))
					continue
				}
				faces, err := parseAll(data)
				if err != nil {
					problems = append(problems, fmt.Sprintf("%s: %v", de.Name(), err))
					continue
				}
				for _, f := range faces {
					add(displayName(f, de.Name()), User, de.Name(), f)
				}
			}
		}
	}

	// Keep built-ins first, then everything else alphabetically.
	sort.SliceStable(list, func(i, j int) bool {
		if (list[i].source == Builtin) != (list[j].source == Builtin) {
			return list[i].source == Builtin
		}
		if list[i].source == Builtin {
			return false // keep the hand-picked built-in order
		}
		return strings.ToLower(list[i].name) < strings.ToLower(list[j].name)
	})

	mu.Lock()
	entries = list
	byName = seen
	loaded = true
	loadErr = problems
	mu.Unlock()
}

// Problems lists fonts that failed to load on the last scan.
func Problems() []string {
	ensureLoaded()
	mu.RLock()
	defer mu.RUnlock()
	return append([]string(nil), loadErr...)
}

// Names returns every available font name, built-ins first.
func Names() []string {
	ensureLoaded()
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.name
	}
	return out
}

// Has reports whether a font with this name is available.
func Has(name string) bool {
	ensureLoaded()
	mu.RLock()
	defer mu.RUnlock()
	return byName[strings.ToLower(name)] != nil
}

// Resolve returns name if it exists, otherwise Default.
func Resolve(name string) string {
	if name != "" && Has(name) {
		return name
	}
	return Default
}

// Face builds a font face for the named font at size (points) and dpi.
// Unknown names fall back to Default. Faces are not safe for concurrent use,
// so build one per render.
func Face(name string, size, dpi float64) (font.Face, error) {
	ensureLoaded()
	mu.RLock()
	e := byName[strings.ToLower(name)]
	if e == nil {
		e = byName[strings.ToLower(Default)]
	}
	mu.RUnlock()
	if e == nil {
		return nil, errors.New("no fonts available")
	}
	if size < 1 {
		size = 1
	}
	return opentype.NewFace(e.font, &opentype.FaceOptions{
		Size:    size,
		DPI:     dpi,
		Hinting: font.HintingFull,
	})
}

// IsFontFile reports whether a file name looks like a font this app reads.
func IsFontFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ttf", ".otf", ".ttc", ".otc":
		return true
	}
	return false
}

// Install validates font data and copies it into the user fonts folder.
// It returns the display names of the fonts it added.
func Install(fileName string, data []byte) ([]string, error) {
	if !IsFontFile(fileName) {
		return nil, fmt.Errorf("%s is not a .ttf, .otf or .ttc font file", fileName)
	}
	faces, err := parseAll(data)
	if err != nil {
		return nil, fmt.Errorf("can't read %s as a font: %w", fileName, err)
	}
	dir, err := UserDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	dest := filepath.Join(dir, filepath.Base(fileName))
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return nil, err
	}
	Reload()
	// Return the names as listed (a clash with an existing font gets " (2)").
	var names []string
	mu.RLock()
	for _, e := range entries {
		if e.source == User && strings.EqualFold(e.file, filepath.Base(fileName)) {
			names = append(names, e.name)
		}
	}
	mu.RUnlock()
	if len(names) == 0 {
		for _, f := range faces {
			names = append(names, displayName(f, fileName))
		}
	}
	return names, nil
}

// parseAll reads a single font or every font in a collection (.ttc/.otc).
func parseAll(data []byte) ([]*opentype.Font, error) {
	if f, err := opentype.Parse(data); err == nil {
		if err := probe(f); err != nil {
			return nil, err
		}
		return []*opentype.Font{f}, nil
	}
	c, err := opentype.ParseCollection(data)
	if err != nil {
		return nil, err
	}
	var out []*opentype.Font
	for i := 0; i < c.NumFonts(); i++ {
		f, err := c.Font(i)
		if err != nil {
			continue
		}
		if probe(f) == nil {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("collection has no usable fonts")
	}
	return out, nil
}

// probe makes sure a face can actually be built (catches fonts that parse but
// can't be rasterized, e.g. bitmap-only or broken files).
func probe(f *opentype.Font) error {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 12, DPI: 72})
	if err != nil {
		return err
	}
	return face.Close()
}

func displayName(f *opentype.Font, fileName string) string {
	var buf sfnt.Buffer
	if n, err := f.Name(&buf, sfnt.NameIDFull); err == nil && strings.TrimSpace(n) != "" {
		return n
	}
	if n, err := f.Name(&buf, sfnt.NameIDFamily); err == nil && strings.TrimSpace(n) != "" {
		return n
	}
	return strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
}
