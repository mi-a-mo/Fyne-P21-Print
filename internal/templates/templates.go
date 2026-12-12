// Package templates stores named label templates as JSON files in the user's
// config folder (on Windows: %AppData%\nelko-print\templates).
package templates

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const format = "nelko-template-v1"

// Modes a template can hold.
const (
	ModeText     = "text"
	ModeDesigner = "designer"
)

// TextSettings is everything on the Text tab.
type TextSettings struct {
	Text          string  `json:"text"`
	Font          string  `json:"font,omitempty"`
	FontSize      float64 `json:"fontSize"`
	Vertical      bool    `json:"vertical,omitempty"`
	Invert        bool    `json:"invert,omitempty"`
	WordBreakOnly bool    `json:"wordBreakOnly,omitempty"`
}

// Template is one saved label plus the print settings that go with it.
type Template struct {
	Format    string          `json:"format"`
	Mode      string          `json:"mode"`
	LabelSize string          `json:"labelSize"`
	Density   int             `json:"density"`
	Copies    int             `json:"copies"`
	Text      *TextSettings   `json:"text,omitempty"`
	Design    json.RawMessage `json:"design,omitempty"` // label.MarshalDocument output
}

// dirOverride lets tests point the library at a temp folder.
var dirOverride string

// Dir returns (and creates) the templates folder.
func Dir() (string, error) {
	dir := dirOverride
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, "nelko-print", "templates")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// CleanName turns user input into a safe file name, or "" if nothing is left.
func CleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '-'
		}
		return r
	}, name)
	name = strings.Trim(strings.TrimSpace(name), ".")
	if len(name) > 80 {
		name = name[:80]
	}
	return strings.TrimSpace(name)
}

func path(name string) (string, error) {
	clean := CleanName(name)
	if clean == "" {
		return "", errors.New("template name is empty")
	}
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, clean+".json"), nil
}

// List returns saved template names, alphabetically.
func List() ([]string, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			names = append(names, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		}
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return names, nil
}

// Exists reports whether a template with this name is saved.
func Exists(name string) bool {
	p, err := path(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// Save writes t under name, replacing any existing template of that name.
func Save(name string, t *Template) error {
	p, err := path(name)
	if err != nil {
		return err
	}
	t.Format = format
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Load reads the named template.
func Load(name string) (*Template, error) {
	p, err := path(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var t Template
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("template %q is damaged: %w", name, err)
	}
	if t.Format != format {
		return nil, fmt.Errorf("template %q has an unknown format %q", name, t.Format)
	}
	switch t.Mode {
	case ModeText:
		if t.Text == nil {
			return nil, fmt.Errorf("template %q has no text settings", name)
		}
	case ModeDesigner:
		if len(t.Design) == 0 {
			return nil, fmt.Errorf("template %q has no design", name)
		}
	default:
		return nil, fmt.Errorf("template %q has an unknown mode %q", name, t.Mode)
	}
	return &t, nil
}

// Delete removes the named template.
func Delete(name string) error {
	p, err := path(name)
	if err != nil {
		return err
	}
	return os.Remove(p)
}
