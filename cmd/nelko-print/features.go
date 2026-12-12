package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"nelko-print/internal/csvdata"
	"nelko-print/internal/fonts"
	"nelko-print/internal/imaging"
	"nelko-print/internal/label"
	"nelko-print/internal/templates"
	"nelko-print/internal/tspl"
)

// openFolder shows a folder in Explorer / Finder / the file manager.
func (a *App) openFolder(dir string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		dialog.ShowError(err, a.window)
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	// explorer.exe returns exit code 1 even on success, so ignore Wait's result.
	if err := cmd.Start(); err != nil {
		dialog.ShowInformation("Folder", dir, a.window)
		return
	}
	go cmd.Wait()
}

// ===========================================================================
// Fonts
// ===========================================================================

func (a *App) addFontDialog() {
	fd := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		if r == nil {
			return
		}
		defer r.Close()
		data, err := io.ReadAll(r)
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		names, err := fonts.Install(r.URI().Name(), data)
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		a.reloadFonts(false)
		if len(names) > 0 {
			a.textFontSelect.SetSelected(fonts.Resolve(names[0]))
		}
		dialog.ShowInformation("Font added",
			"Added: "+strings.Join(names, ", ")+"\n\nIt's now in the Font list on the Text tab\nand for Designer text.", a.window)
	}, a.window)
	fd.SetFilter(storage.NewExtensionFileFilter([]string{".ttf", ".otf", ".ttc", ".otc"}))
	fd.Show()
}

func (a *App) openFontsFolder() {
	dir, err := fonts.UserDir()
	if err != nil {
		dialog.ShowError(err, a.window)
		return
	}
	a.openFolder(dir)
}

// reloadFonts rescans fonts and refreshes every font list.
func (a *App) reloadFonts(report bool) {
	fonts.Reload()
	names := fonts.Names()
	a.textFont = fonts.Resolve(a.textFont)
	a.textFontSelect.Options = names
	a.textFontSelect.Refresh()
	a.textFontSelect.SetSelected(a.textFont)
	if a.designCanvas != nil {
		a.refreshDesignerProps()
		a.designCanvas.Rebuild()
	}
	a.refreshPreview()
	if report {
		msg := fmt.Sprintf("%d fonts available.", len(names))
		if probs := fonts.Problems(); len(probs) > 0 {
			msg += "\n\nThese files couldn't be loaded:\n" + strings.Join(probs, "\n")
		}
		dialog.ShowInformation("Fonts reloaded", msg, a.window)
	}
}

// ===========================================================================
// Templates
// ===========================================================================

func (a *App) buildTemplatesSection() fyne.CanvasObject {
	a.templateSelect = widget.NewSelect(nil, nil)
	a.templateSelect.PlaceHolder = "(no templates yet)"
	loadBtn := widget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() {
		if name := a.templateSelect.Selected; name != "" {
			a.loadTemplate(name)
		}
	})
	saveBtn := widget.NewButtonWithIcon("", theme.DocumentSaveIcon(), func() { a.saveTemplateDialog() })
	delBtn := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
		name := a.templateSelect.Selected
		if name == "" {
			return
		}
		dialog.ShowConfirm("Delete template", fmt.Sprintf("Delete the template %q?", name), func(ok bool) {
			if !ok {
				return
			}
			if err := templates.Delete(name); err != nil {
				dialog.ShowError(err, a.window)
			}
			a.refreshTemplateList()
		}, a.window)
	})
	return container.NewVBox(
		widget.NewLabel("Templates (open / save / delete)"),
		container.NewBorder(nil, nil, nil, container.NewHBox(loadBtn, saveBtn, delBtn), a.templateSelect),
	)
}

func (a *App) openTemplatesFolder() {
	dir, err := templates.Dir()
	if err != nil {
		dialog.ShowError(err, a.window)
		return
	}
	a.openFolder(dir)
}

func (a *App) refreshTemplateList() {
	if a.templateSelect == nil {
		return
	}
	names, err := templates.List()
	if err != nil {
		names = nil
	}
	keep := a.templateSelect.Selected
	a.templateSelect.Options = names
	if len(names) == 0 {
		a.templateSelect.PlaceHolder = "(no templates yet)"
	} else {
		a.templateSelect.PlaceHolder = "Choose a template..."
	}
	a.templateSelect.ClearSelected()
	for _, n := range names {
		if n == keep {
			a.templateSelect.SetSelected(n)
		}
	}
	a.templateSelect.Refresh()
}

// currentTemplate captures the active tab's label plus print settings.
func (a *App) currentTemplate() (*templates.Template, error) {
	t := &templates.Template{
		LabelSize: a.labelSize.Name,
		Density:   a.density,
		Copies:    a.copies,
	}
	switch a.activeTab {
	case tabText:
		t.Mode = templates.ModeText
		t.Text = &templates.TextSettings{
			Text:          a.textEntry.Text,
			Font:          a.textFont,
			FontSize:      a.fontSize,
			Vertical:      a.orientation == imaging.Vertical,
			Invert:        a.textInvert,
			WordBreakOnly: a.wordBreakOnly,
		}
	case tabDesigner:
		data, err := label.MarshalDocument(a.designDoc)
		if err != nil {
			return nil, err
		}
		t.Mode = templates.ModeDesigner
		t.Design = data
	default:
		return nil, fmt.Errorf("templates save Text or Designer labels.\nTo keep a picture in a template, add it in the Designer with + Image")
	}
	return t, nil
}

func (a *App) saveTemplateDialog() {
	t, err := a.currentTemplate()
	if err != nil {
		dialog.ShowError(err, a.window)
		return
	}
	entry := widget.NewEntry()
	entry.SetPlaceHolder("e.g. Spice jar, Leftovers, Freezer bag")
	entry.SetText(a.templateSelect.Selected)
	dialog.ShowForm("Save "+a.activeTab+" label as template", "Save", "Cancel",
		[]*widget.FormItem{widget.NewFormItem("Name", entry)},
		func(ok bool) {
			if !ok {
				return
			}
			name := templates.CleanName(entry.Text)
			if name == "" {
				dialog.ShowError(fmt.Errorf("please enter a name"), a.window)
				return
			}
			save := func() {
				if err := templates.Save(name, t); err != nil {
					dialog.ShowError(err, a.window)
					return
				}
				a.refreshTemplateList()
				a.templateSelect.SetSelected(name)
				a.statusLabel.SetText(fmt.Sprintf("Saved template %q", name))
			}
			if templates.Exists(name) {
				dialog.ShowConfirm("Replace template", fmt.Sprintf("A template named %q already exists. Replace it?", name),
					func(yes bool) {
						if yes {
							save()
						}
					}, a.window)
				return
			}
			save()
		}, a.window)
}

func (a *App) loadTemplate(name string) {
	t, err := templates.Load(name)
	if err != nil {
		dialog.ShowError(err, a.window)
		return
	}

	// Print settings first (label size also resizes the Designer canvas).
	for _, size := range tspl.AllSizes {
		if size.Name == t.LabelSize {
			a.sizeSelect.SetSelected(size.Name)
		}
	}
	if t.Density >= 0 && t.Density <= 15 {
		a.density = t.Density
		a.densitySlider.SetValue(float64(t.Density))
	}
	if t.Copies > 0 {
		a.copies = t.Copies
		a.copiesEntry.SetText(strconv.Itoa(t.Copies))
	}

	switch t.Mode {
	case templates.ModeText:
		s := t.Text
		a.textFont = fonts.Resolve(s.Font)
		a.textFontSelect.SetSelected(a.textFont)
		if s.FontSize > 0 {
			a.fontSize = s.FontSize
			a.fontSizeSlider.SetValue(s.FontSize)
		}
		if s.Vertical {
			a.orientation = imaging.Vertical
			a.orientationSelect.SetSelected("Vertical")
		} else {
			a.orientation = imaging.Horizontal
			a.orientationSelect.SetSelected("Horizontal")
		}
		a.textInvert = s.Invert
		a.textInvertCheck.SetChecked(s.Invert)
		a.wordBreakOnly = s.WordBreakOnly
		a.wordBreakCheck.SetChecked(s.WordBreakOnly)
		a.textEntry.SetText(s.Text)
		a.activeTab = tabText
		a.tabs.Select(a.tabItems[tabText])
	case templates.ModeDesigner:
		doc, err := label.UnmarshalDocument(t.Design)
		if err != nil {
			dialog.ShowError(fmt.Errorf("template %q: %w", name, err), a.window)
			return
		}
		a.designDoc = doc
		a.designCanvas.SetDocument(doc)
		a.activeTab = tabDesigner
		a.tabs.Select(a.tabItems[tabDesigner])
		a.rebuildDesigner()
	}

	if missing := a.missingFonts(t); len(missing) > 0 {
		dialog.ShowInformation("Missing fonts",
			"This template uses fonts that aren't installed, so Go Regular is used instead:\n"+
				strings.Join(missing, "\n")+"\n\nAdd them with Fonts > Add Font...", a.window)
	}
	a.refreshPreview()
	a.statusLabel.SetText(fmt.Sprintf("Loaded template %q", name))
}

func (a *App) missingFonts(t *templates.Template) []string {
	var missing []string
	check := func(n string) {
		if n != "" && !fonts.Has(n) {
			for _, m := range missing {
				if m == n {
					return
				}
			}
			missing = append(missing, n)
		}
	}
	if t.Text != nil {
		check(t.Text.Font)
	}
	if t.Mode == templates.ModeDesigner && a.designDoc != nil {
		for _, el := range a.designDoc.Elements {
			if te, ok := el.(*label.TextElement); ok {
				check(te.FontName)
			}
		}
	}
	return missing
}

// ===========================================================================
// CSV batch printing
// ===========================================================================

func (a *App) buildCSVSection() fyne.CanvasObject {
	importBtn := widget.NewButtonWithIcon("Import CSV", theme.FileIcon(), func() { a.importCSV() })
	a.csvClearBtn = widget.NewButtonWithIcon("", theme.ContentClearIcon(), func() { a.clearCSV() })
	a.csvInfo = widget.NewLabel("Print one label per spreadsheet row.\nUse {{ColumnName}} in your text.")
	a.csvInfo.Wrapping = fyne.TextWrapWord

	a.csvRowLabel = widget.NewLabel("")
	prev := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() { a.moveCSVRow(-1) })
	next := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() { a.moveCSVRow(1) })
	a.csvNav = container.NewBorder(nil, nil, prev, next, container.NewCenter(a.csvRowLabel))

	a.printAllCheck = widget.NewCheck("Print all rows", func(b bool) {
		a.printAllRows = b
	})
	a.printAllCheck.SetChecked(a.printAllRows)

	box := container.NewVBox(
		widget.NewLabel("Batch print (CSV)"),
		container.NewBorder(nil, nil, nil, a.csvClearBtn, importBtn),
		a.csvInfo,
		a.csvNav,
		a.printAllCheck,
	)
	a.updateCSVUI()
	return box
}

func (a *App) currentRow() map[string]string {
	if a.csv == nil || len(a.csv.Rows) == 0 {
		return nil
	}
	if a.csvIndex < 0 || a.csvIndex >= len(a.csv.Rows) {
		a.csvIndex = 0
	}
	return a.csv.Rows[a.csvIndex]
}

func (a *App) importCSV() {
	fd := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		if r == nil {
			return
		}
		defer r.Close()
		data, err := io.ReadAll(r)
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		tb, err := csvdata.Parse(data)
		if err != nil {
			dialog.ShowError(fmt.Errorf("%s: %w", r.URI().Name(), err), a.window)
			return
		}
		a.csv = tb
		a.csvName = r.URI().Name()
		a.csvIndex = 0
		a.updateCSVUI()
		a.refreshInsertPickers()
		a.refreshPreview()

		var tags []string
		for _, h := range tb.Headers {
			tags = append(tags, "{{"+h+"}}")
		}
		dialog.ShowInformation("CSV loaded",
			fmt.Sprintf("%d rows from %s.\n\nPut these in your label text (or pick them from the Insert list):\n%s\n\nUse the arrows to preview rows. Print makes one label per row.",
				len(tb.Rows), a.csvName, strings.Join(tags, "  ")), a.window)
	}, a.window)
	fd.SetFilter(storage.NewExtensionFileFilter([]string{".csv", ".txt", ".tsv"}))
	fd.Show()
}

func (a *App) clearCSV() {
	a.csv = nil
	a.csvName = ""
	a.csvIndex = 0
	a.updateCSVUI()
	a.refreshInsertPickers()
	a.refreshPreview()
}

func (a *App) moveCSVRow(delta int) {
	if a.csv == nil {
		return
	}
	n := len(a.csv.Rows)
	a.csvIndex = (a.csvIndex + delta + n) % n
	a.updateCSVUI()
	a.refreshPreview()
}

func (a *App) updateCSVUI() {
	if a.csvInfo == nil {
		return
	}
	if a.csv == nil {
		a.csvInfo.SetText("Print one label per spreadsheet row.\nUse {{ColumnName}} in your text.")
		a.csvNav.Hide()
		a.printAllCheck.Hide()
		a.csvClearBtn.Disable()
		return
	}
	a.csvInfo.SetText(fmt.Sprintf("%s: %d rows\nColumns: %s", a.csvName, len(a.csv.Rows), strings.Join(a.csv.Headers, ", ")))
	a.csvRowLabel.SetText(fmt.Sprintf("Previewing row %d of %d", a.csvIndex+1, len(a.csv.Rows)))
	a.csvNav.Show()
	a.printAllCheck.Show()
	a.csvClearBtn.Enable()
}
