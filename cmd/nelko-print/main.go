package main

import (
	"errors"
	"fmt"
	"image"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"nelko-print/internal/csvdata"
	"nelko-print/internal/fonts"
	"nelko-print/internal/imaging"
	"nelko-print/internal/label"
	"nelko-print/internal/placeholder"
	"nelko-print/internal/printer"
	"nelko-print/internal/tspl"
)

const (
	AppVersion = "1.4.0"
	AppName    = "Nelko P21 Print"
)

// Tab names (also used to know what Print should print).
const (
	tabImage    = "Image"
	tabText     = "Text"
	tabDesigner = "Designer"
)

// batchGap is the pause between labels in a CSV batch, per copy, so the
// printer's buffer isn't flooded. Untested guess: raise it if labels get
// dropped or merged, lower it if batches feel slow.
const batchGap = 1500 * time.Millisecond

type App struct {
	fyneApp    fyne.App
	window     fyne.Window
	printer    *printer.Printer
	rfcommConn *printer.RFCOMMConnection
	imageImg   image.Image // the picture loaded on the Image tab
	previewImg *canvas.Image

	// Settings
	labelSize tspl.LabelSize
	density   int
	threshold uint8
	copies    int
	invert    bool

	// Widgets that need updating
	statusLabel      *widget.Label
	batteryLabel     *widget.Label
	connectBtn       *widget.Button
	manualConnectBtn *widget.Button
	printBtn         *widget.Button
	btDeviceSelect   *widget.Select
	portSelect       *widget.Select
	refreshBTBtn     *widget.Button
	sizeSelect       *widget.Select
	densitySlider    *widget.Slider
	copiesEntry      *widget.Entry

	// Bluetooth devices cache
	btDevices []printer.BluetoothDevice
	connName  string

	// Tabs
	tabs      *container.AppTabs
	tabItems  map[string]*container.TabItem
	activeTab string
	// "Insert…" dropdowns, refilled when a CSV is loaded or cleared
	textInsertPick   *widget.Select
	designInsertPick *widget.Select

	// Text mode
	textEntry         *widget.Entry
	textFontSelect    *widget.Select
	orientationSelect *widget.Select
	fontSizeSlider    *widget.Slider
	textInvertCheck   *widget.Check
	wordBreakCheck    *widget.Check
	orientation       imaging.Orientation
	fontSize          float64
	textFont          string
	textInvert        bool
	wordBreakOnly     bool

	// Designer mode
	designDoc    *label.Document
	designCanvas *labelCanvas
	designProps  *fyne.Container

	// Templates
	templateSelect *widget.Select

	// CSV batch
	csv           *csvdata.Table
	csvName       string
	csvIndex      int
	csvInfo       *widget.Label
	csvNav        *fyne.Container
	csvRowLabel   *widget.Label
	csvClearBtn   *widget.Button
	printAllCheck *widget.Check
	printAllRows  bool

	// Printing state
	printing    atomic.Bool
	cancelBatch atomic.Bool

	// Connection health monitor
	healthStop chan struct{}
	batteryOK  bool // printer answered a battery query at connect
}

func main() {
	a := app.New()
	w := a.NewWindow(fmt.Sprintf("%s v%s", AppName, AppVersion))
	w.Resize(fyne.NewSize(860, 700))

	nelkoApp := &App{
		fyneApp:      a,
		window:       w,
		labelSize:    tspl.Label14x40,
		density:      10,
		threshold:    128,
		copies:       1,
		fontSize:     24,
		orientation:  imaging.Horizontal,
		textFont:     fonts.Default,
		designDoc:    &label.Document{},
		activeTab:    tabImage,
		printAllRows: true,
		tabItems:     map[string]*container.TabItem{},
	}

	w.SetMainMenu(nelkoApp.buildMenu())
	w.SetContent(nelkoApp.buildUI())
	w.SetOnClosed(func() {
		nelkoApp.cleanup()
	})
	nelkoApp.refreshTemplateList()
	nelkoApp.refreshPreview()
	w.ShowAndRun()
}

func (a *App) buildMenu() *fyne.MainMenu {
	fontsMenu := fyne.NewMenu("Fonts",
		fyne.NewMenuItem("Add Font...", func() { a.addFontDialog() }),
		fyne.NewMenuItem("Open Fonts Folder", func() { a.openFontsFolder() }),
		fyne.NewMenuItem("Reload Fonts", func() { a.reloadFonts(true) }),
	)
	templatesMenu := fyne.NewMenu("Templates",
		fyne.NewMenuItem("Open Templates Folder", func() { a.openTemplatesFolder() }),
	)
	helpMenu := fyne.NewMenu("Help",
		fyne.NewMenuItem("Date, Time & CSV Placeholders", func() { a.showPlaceholderHelp() }),
		fyne.NewMenuItem("About", func() { a.showAboutDialog() }),
	)
	return fyne.NewMainMenu(fontsMenu, templatesMenu, helpMenu)
}

func (a *App) showAboutDialog() {
	content := container.NewVBox(
		widget.NewLabelWithStyle(AppName, fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		widget.NewLabel(fmt.Sprintf("Version %s", AppVersion)),
		widget.NewSeparator(),
		widget.NewLabel("A label printing app for the Nelko P21 thermal printer."),
		widget.NewLabel(""),
		widget.NewLabel("Based on reverse engineering work from:"),
		widget.NewHyperlink("merlinschumacher/nelko-p21-print", parseURL("https://github.com/merlinschumacher/nelko-p21-print")),
		widget.NewLabel(""),
		widget.NewLabel("Built with Fyne and Go. Bundled fonts are open source"),
		widget.NewLabel("(SIL Open Font License / Apache 2.0)."),
	)
	dialog.ShowCustom("About", "Close", content, a.window)
}

func (a *App) showPlaceholderHelp() {
	text := `Type these anywhere in Text-tab text, Designer text, or barcode data.
They're filled in on the preview and again at the moment you print.

{{date}}               12/12/2026
{{time}}               4:05 PM
{{datetime}}           12/12/2026 4:05 PM
{{date+7}}             7 days from today (also -3, +2w, +6mo, +1y)
{{date:YYYY-MM-DD}}    custom format
{{date+5:MMM D}}       offset and format together

Format codes: YYYY YY  MMMM MMM MM M  DD D  dddd ddd
              HH H (24h)  hh h (12h)  mm  ss  A a (AM/PM)
Put plain words in [brackets]: {{date:[Packed] MMM D}}

CSV: after Import CSV, use {{ColumnName}} (any capitalization).
Print then makes one label per row (uncheck "Print all rows" for just
the row shown). A column named "date" overrides {{date}}.`
	lbl := widget.NewLabel(text)
	lbl.TextStyle = fyne.TextStyle{Monospace: true}
	dialog.ShowCustom("Placeholders", "Close", lbl, a.window)
}

func parseURL(urlStr string) *url.URL {
	u, _ := url.Parse(urlStr)
	return u
}

func (a *App) cleanup() {
	a.cancelBatch.Store(true)
	a.stopHealthMonitor()
	if a.printer != nil {
		a.printer.Close()
	}
	if a.rfcommConn != nil {
		a.rfcommConn.Close()
	}
}

func (a *App) buildUI() fyne.CanvasObject {
	// Status bar
	a.statusLabel = widget.NewLabel("Not connected")
	a.batteryLabel = widget.NewLabel("")

	// === BLUETOOTH CONNECTION SECTION ===
	btLabel := widget.NewLabel("Bluetooth Printer:")
	a.btDeviceSelect = widget.NewSelect([]string{}, func(s string) {})
	a.refreshBTBtn = widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		a.refreshBluetoothDevices()
	})
	a.connectBtn = widget.NewButton("Connect", func() {
		a.connectBluetooth()
	})

	// Refresh BT devices on startup
	go a.refreshBluetoothDevices()

	btRow := container.NewBorder(
		nil, nil, nil,
		container.NewHBox(a.refreshBTBtn, a.connectBtn),
		a.btDeviceSelect,
	)

	// === MANUAL PORT SECTION (advanced) ===
	a.portSelect = widget.NewSelect([]string{}, func(s string) {})
	a.refreshPorts()
	a.manualConnectBtn = widget.NewButton("Connect Port", func() {
		a.connectManualPort()
	})
	manualRefreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		a.refreshPorts()
	})
	manualRow := container.NewBorder(
		nil, nil, nil,
		container.NewHBox(manualRefreshBtn, a.manualConnectBtn),
		a.portSelect,
	)
	advancedContent := container.NewVBox(
		widget.NewLabel("Manual Port (if already connected):"),
		manualRow,
	)

	// === PRINT SETTINGS ===
	sizeOptions := make([]string, len(tspl.AllSizes))
	for i, s := range tspl.AllSizes {
		sizeOptions[i] = s.Name
	}
	a.sizeSelect = widget.NewSelect(sizeOptions, nil)
	a.sizeSelect.SetSelected(a.labelSize.Name)
	a.sizeSelect.OnChanged = func(s string) {
		for _, size := range tspl.AllSizes {
			if size.Name == s {
				a.labelSize = size
				if a.designCanvas != nil {
					a.designCanvas.SetSize(size)
				}
				a.refreshPreview()
				break
			}
		}
	}

	a.densitySlider = widget.NewSlider(0, 15)
	a.densitySlider.Value = float64(a.density)
	a.densitySlider.OnChanged = func(f float64) {
		a.density = int(f)
	}

	a.copiesEntry = widget.NewEntry()
	a.copiesEntry.SetText("1")
	a.copiesEntry.OnChanged = func(s string) {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n > 0 {
			a.copies = n
		}
	}

	a.printBtn = widget.NewButton("Print", func() {
		a.print()
	})
	a.printBtn.Importance = widget.HighImportance
	a.printBtn.Disable()

	// === IMAGE TAB ===
	thresholdSlider := widget.NewSlider(0, 255)
	thresholdSlider.Value = float64(a.threshold)
	thresholdSlider.OnChanged = func(f float64) {
		a.threshold = uint8(f)
		a.refreshPreview()
	}
	invertCheck := widget.NewCheck("Invert", func(b bool) {
		a.invert = b
		a.refreshPreview()
	})
	loadBtn := widget.NewButton("Load Image", func() {
		a.loadImage()
	})
	imageTab := container.NewVBox(
		loadBtn,
		widget.NewForm(
			widget.NewFormItem("Threshold", thresholdSlider),
			widget.NewFormItem("", invertCheck),
		),
	)

	// === TEXT TAB ===
	a.textEntry = widget.NewMultiLineEntry()
	a.textEntry.SetPlaceHolder("Enter label text... e.g. Basil  {{date}}")
	a.textEntry.SetMinRowsVisible(3)
	a.textEntry.OnChanged = func(s string) {
		a.refreshPreview()
	}

	a.orientationSelect = widget.NewSelect([]string{"Horizontal", "Vertical"}, nil)
	a.orientationSelect.SetSelected("Horizontal")
	a.orientationSelect.OnChanged = func(s string) {
		if s == "Vertical" {
			a.orientation = imaging.Vertical
		} else {
			a.orientation = imaging.Horizontal
		}
		a.refreshPreview()
	}

	a.textFontSelect = widget.NewSelect(fonts.Names(), nil)
	a.textFontSelect.SetSelected(a.textFont)
	a.textFontSelect.OnChanged = func(s string) {
		a.textFont = s
		a.refreshPreview()
	}
	addFontBtn := widget.NewButtonWithIcon("", theme.ContentAddIcon(), func() { a.addFontDialog() })
	fontRow := container.NewBorder(nil, nil, nil, addFontBtn, a.textFontSelect)

	a.fontSizeSlider = widget.NewSlider(4, 72)
	a.fontSizeSlider.Value = a.fontSize
	a.fontSizeSlider.OnChanged = func(f float64) {
		a.fontSize = f
		a.refreshPreview()
	}

	a.textInvertCheck = widget.NewCheck("Invert", func(b bool) {
		a.textInvert = b
		a.refreshPreview()
	})
	a.wordBreakCheck = widget.NewCheck("Break on space only", func(b bool) {
		a.wordBreakOnly = b
		a.refreshPreview()
	})

	textInsert := a.newInsertPicker(func(tag string) {
		a.textEntry.SetText(a.textEntry.Text + tag)
		a.refreshPreview()
	})
	a.textInsertPick = textInsert

	textTab := container.NewVBox(
		a.textEntry,
		widget.NewForm(
			widget.NewFormItem("Insert", textInsert),
			widget.NewFormItem("Font", fontRow),
			widget.NewFormItem("Orientation", a.orientationSelect),
			widget.NewFormItem("Font Size", a.fontSizeSlider),
			widget.NewFormItem("", a.textInvertCheck),
			widget.NewFormItem("", a.wordBreakCheck),
		),
	)

	// === TABS ===
	a.tabItems[tabImage] = container.NewTabItem(tabImage, imageTab)
	a.tabItems[tabText] = container.NewTabItem(tabText, container.NewVScroll(textTab))
	a.tabItems[tabDesigner] = container.NewTabItem(tabDesigner, a.buildDesignerTab())
	a.tabs = container.NewAppTabs(a.tabItems[tabImage], a.tabItems[tabText], a.tabItems[tabDesigner])
	a.tabs.OnSelected = func(ti *container.TabItem) {
		a.activeTab = ti.Text
		a.refreshPreview()
	}

	// Preview
	a.previewImg = canvas.NewImageFromImage(nil)
	a.previewImg.SetMinSize(fyne.NewSize(150, 160))
	a.previewImg.FillMode = canvas.ImageFillContain

	// Left panel - Connection, settings, templates, batch
	leftPanel := container.NewVBox(
		btLabel,
		btRow,
		widget.NewSeparator(),
		widget.NewAccordion(
			widget.NewAccordionItem("Advanced", advancedContent),
		),
		widget.NewSeparator(),
		widget.NewLabel("Label Size"),
		a.sizeSelect,
		widget.NewLabel("Density"),
		a.densitySlider,
		widget.NewLabel("Copies"),
		a.copiesEntry,
		widget.NewSeparator(),
		a.buildTemplatesSection(),
		widget.NewSeparator(),
		a.buildCSVSection(),
		widget.NewSeparator(),
		a.printBtn,
	)

	// Right panel: draggable split between the editing tabs (top) and the
	// shared mono preview (bottom).
	rightPanel := container.NewVSplit(a.tabs, container.NewCenter(a.previewImg))
	rightPanel.SetOffset(0.66)

	content := container.NewHSplit(container.NewVScroll(leftPanel), rightPanel)
	content.SetOffset(0.36)

	return container.NewBorder(
		nil,
		container.NewHBox(a.statusLabel, layout.NewSpacer(), a.batteryLabel),
		nil, nil,
		content,
	)
}

// newInsertPicker makes an "Insert…" dropdown of date/time tags plus the
// loaded CSV's columns. insert receives the tag text.
func (a *App) newInsertPicker(insert func(tag string)) *widget.Select {
	sel := widget.NewSelect(nil, nil)
	sel.PlaceHolder = "Insert date, time or CSV column..."
	sel.OnChanged = func(choice string) {
		if choice == "" {
			return
		}
		if tag := insertTag(choice); tag != "" {
			insert(tag)
		}
		sel.ClearSelected()
	}
	a.fillInsertPicker(sel)
	return sel
}

var insertChoices = []struct{ label, tag string }{
	{"Today's date  (12/12/2026)", "{{date}}"},
	{"Time  (4:05 PM)", "{{time}}"},
	{"Date and time", "{{datetime}}"},
	{"Date in 3 days", "{{date+3}}"},
	{"Date in 1 week", "{{date+1w}}"},
	{"Date in 1 month", "{{date+1mo}}"},
	{"Short date  (Dec 12)", "{{date:MMM D}}"},
	{"ISO date  (2026-12-12)", "{{date:YYYY-MM-DD}}"},
}

const csvChoicePrefix = "CSV column: "

func insertTag(choice string) string {
	for _, c := range insertChoices {
		if c.label == choice {
			return c.tag
		}
	}
	if strings.HasPrefix(choice, csvChoicePrefix) {
		return "{{" + strings.TrimPrefix(choice, csvChoicePrefix) + "}}"
	}
	return ""
}

func (a *App) fillInsertPicker(sel *widget.Select) {
	var opts []string
	for _, c := range insertChoices {
		opts = append(opts, c.label)
	}
	if a.csv != nil {
		for _, h := range a.csv.Headers {
			opts = append(opts, csvChoicePrefix+h)
		}
	}
	sel.Options = opts
	sel.Refresh()
}

func (a *App) refreshInsertPickers() {
	for _, sel := range []*widget.Select{a.textInsertPick, a.designInsertPick} {
		if sel != nil {
			a.fillInsertPicker(sel)
		}
	}
}

// ---------------------------------------------------------------------------
// Rendering: one place decides what the current label looks like, used by
// both the preview and Print (so Print always matches what you see).
// ---------------------------------------------------------------------------

var errNothingToPrint = errors.New("nothing to print")

// renderLabel renders the active tab's label with placeholders filled from
// now and row. rotate says whether the preview should be turned to landscape.
func (a *App) renderLabel(now time.Time, row map[string]string) (img image.Image, rotate bool, err error) {
	expand := func(s string) string { return placeholder.Expand(s, now, row) }
	switch a.activeTab {
	case tabText:
		text := expand(a.textEntry.Text)
		if strings.TrimSpace(text) == "" {
			return nil, false, fmt.Errorf("%w: type some text on the Text tab", errNothingToPrint)
		}
		img, err = imaging.RenderTextWithOptions(text, a.labelSize.PixelW, a.labelSize.PixelH, imaging.TextOptions{
			FontSize:      a.fontSize,
			Orientation:   a.orientation,
			Invert:        a.textInvert,
			WordBreakOnly: a.wordBreakOnly,
			FontName:      a.textFont,
		})
		return img, a.orientation == imaging.Vertical, err
	case tabDesigner:
		if a.designDoc == nil || len(a.designDoc.Elements) == 0 {
			return nil, true, fmt.Errorf("%w: the design is empty", errNothingToPrint)
		}
		return label.Render(label.Expanded(a.designDoc, expand), a.labelSize), true, nil
	default:
		if a.imageImg == nil {
			return nil, false, fmt.Errorf("%w: load an image first", errNothingToPrint)
		}
		return a.imageImg, false, nil
	}
}

// toMono converts a rendered label to 1-bit. The Image tab's threshold and
// invert only apply to photos; text and designs are already black and white
// (and have their own invert options). forPrinter flips bits to the printer's
// convention (1 = white).
func (a *App) toMono(img image.Image, forPrinter bool) []byte {
	thr, inv := uint8(128), false
	if a.activeTab == tabImage {
		thr, inv = a.threshold, a.invert
	}
	if forPrinter {
		inv = !inv
	}
	return imaging.ToMonochrome(img, a.labelSize.PixelW, a.labelSize.PixelH, thr, inv)
}

func (a *App) refreshPreview() {
	if a.previewImg == nil {
		return
	}
	img, rotate, err := a.renderLabel(time.Now(), a.currentRow())
	if err != nil {
		a.previewImg.Image = nil
		a.previewImg.Refresh()
		return
	}
	prev := imaging.PreviewMonochrome(a.toMono(img, false), a.labelSize.PixelW, a.labelSize.PixelH)
	if rotate {
		prev = imaging.RotatePreviewForDisplay(prev)
	}
	a.previewImg.Image = prev
	a.previewImg.Refresh()
}

// ---------------------------------------------------------------------------
// Connection
// ---------------------------------------------------------------------------

func (a *App) refreshBluetoothDevices() {
	a.statusLabel.SetText("Scanning for paired devices...")

	devices, err := printer.ListPairedBluetoothDevices()
	if err != nil {
		a.statusLabel.SetText(fmt.Sprintf("BT scan failed: %v", err))
		return
	}

	a.btDevices = devices
	options := make([]string, len(devices))
	for i, d := range devices {
		options[i] = fmt.Sprintf("%s (%s)", d.Name, d.MAC)
	}

	a.btDeviceSelect.Options = options
	if len(options) > 0 {
		// Try to auto-select a Nelko device if present
		selectedIdx := 0
		for i, d := range devices {
			if strings.Contains(strings.ToLower(d.Name), "nelko") ||
				strings.Contains(strings.ToLower(d.Name), "p21") {
				selectedIdx = i
				break
			}
		}
		a.btDeviceSelect.SetSelected(options[selectedIdx])
	} else {
		a.btDeviceSelect.ClearSelected()
	}
	a.btDeviceSelect.Refresh()

	a.statusLabel.SetText(fmt.Sprintf("Found %d paired device(s)", len(devices)))
}

func (a *App) refreshPorts() {
	var ports []string
	addPort := func(p string) {
		for _, existing := range ports {
			if existing == p {
				return
			}
		}
		ports = append(ports, p)
	}

	// /dev/rfcomm* (Linux)
	if rf, err := printer.FindRFCOMMDevices(); err == nil {
		for _, p := range rf {
			addPort(p)
		}
	}
	// Platform-detected serial ports (COM* on Windows, /dev/cu.* on macOS, etc.)
	if platPorts, err := printer.ListSerialPorts(); err == nil {
		for _, p := range platPorts {
			addPort(p)
		}
	}
	// Common Linux serial ports
	for _, p := range []string{"/dev/ttyUSB0", "/dev/ttyACM0"} {
		if _, err := os.Stat(p); err == nil {
			addPort(p)
		}
	}

	a.portSelect.Options = ports
	if len(ports) > 0 {
		a.portSelect.SetSelected(ports[0])
	}
	a.portSelect.Refresh()
}

func (a *App) getSelectedBluetoothDevice() *printer.BluetoothDevice {
	selectedIdx := a.btDeviceSelect.SelectedIndex()
	if selectedIdx < 0 || selectedIdx >= len(a.btDevices) {
		return nil
	}
	return &a.btDevices[selectedIdx]
}

func (a *App) setConnectControls(connecting bool) {
	if connecting {
		a.connectBtn.Disable()
		a.manualConnectBtn.Disable()
		a.btDeviceSelect.Disable()
		a.refreshBTBtn.Disable()
		return
	}
	a.connectBtn.Enable()
	a.manualConnectBtn.Enable()
	a.btDeviceSelect.Enable()
	a.refreshBTBtn.Enable()
}

func (a *App) connectBluetooth() {
	// If already connected, disconnect
	if a.printer != nil {
		a.disconnect()
		return
	}

	device := a.getSelectedBluetoothDevice()
	if device == nil {
		dialog.ShowError(fmt.Errorf("no Bluetooth device selected"), a.window)
		return
	}
	if err := printer.CheckRFCOMMInstalled(); err != nil {
		dialog.ShowError(err, a.window)
		return
	}
	if printer.CheckPrivilegeHelper() == "" {
		dialog.ShowError(fmt.Errorf("no privilege helper found (need pkexec or sudo)"), a.window)
		return
	}

	a.setConnectControls(true)
	dev := *device

	go func() {
		a.statusLabel.SetText(fmt.Sprintf("Connecting to %s...", dev.Name))

		conn, err := printer.EstablishRFCOMM(dev.MAC, 1, func(status string) {
			a.statusLabel.SetText(status)
		})
		if err != nil {
			a.statusLabel.SetText(fmt.Sprintf("Connection failed: %v", err))
			a.setConnectControls(false)
			dialog.ShowError(fmt.Errorf("failed to connect: %v", err), a.window)
			return
		}

		p, err := printer.Connect(conn.DevicePath)
		if err != nil {
			conn.Close()
			a.statusLabel.SetText(fmt.Sprintf("Serial connect failed: %v", err))
			a.setConnectControls(false)
			dialog.ShowError(err, a.window)
			return
		}

		a.rfcommConn = conn
		a.onConnected(p, dev.Name)
		a.connectBtn.SetText("Disconnect")
		a.connectBtn.Enable()
		a.refreshPorts()
	}()
}

func (a *App) connectManualPort() {
	// If already connected, disconnect
	if a.printer != nil {
		a.disconnect()
		return
	}

	port := a.portSelect.Selected
	if port == "" {
		dialog.ShowError(fmt.Errorf("no port selected"), a.window)
		return
	}

	a.setConnectControls(true)
	a.statusLabel.SetText(fmt.Sprintf("Opening %s...", port))
	go func() {
		p, err := printer.Connect(port)
		if err != nil {
			a.setConnectControls(false)
			a.statusLabel.SetText("Not connected")
			dialog.ShowError(err, a.window)
			return
		}
		a.onConnected(p, port)
		a.manualConnectBtn.SetText("Disconnect")
		a.manualConnectBtn.Enable()
	}()
}

// onConnected finishes either kind of connection.
func (a *App) onConnected(p *printer.Printer, name string) {
	a.printer = p
	a.connName = name
	a.statusLabel.SetText(fmt.Sprintf("Connected to %s", name))

	a.batteryOK = false
	if batt, err := p.GetBattery(); err == nil {
		a.batteryOK = true
		a.batteryLabel.SetText(fmt.Sprintf("Battery: %d%%", batt))
	}

	if !a.printing.Load() {
		a.printBtn.Enable()
	}
	a.startHealthMonitor()
}

// startHealthMonitor watches the connection and warns when it drops.
// Linux/macOS: the serial device node disappears when Bluetooth drops.
// Windows: the COM port never disappears, so instead we ask the printer for
// its battery level every 15 s (skipped while printing) and warn after two
// misses in a row. Only used if the printer answered at connect time.
func (a *App) startHealthMonitor() {
	a.stopHealthMonitor()
	stop := make(chan struct{})
	a.healthStop = stop
	p := a.printer
	usePoll := runtime.GOOS == "windows" && a.batteryOK
	interval := 5 * time.Second
	if usePoll {
		interval = 15 * time.Second
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		misses := 0
		warned := false
		for {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			if p == nil || a.printer != p {
				return
			}
			if !usePoll {
				if !p.Alive() {
					a.statusLabel.SetText("Printer disconnected (Bluetooth link lost / powered off)")
				}
				continue
			}
			if a.printing.Load() {
				continue
			}
			level, busy, err := p.PollBattery()
			if busy {
				continue
			}
			if err != nil {
				misses++
				if misses >= 2 && !warned {
					warned = true
					a.batteryLabel.SetText("")
					a.statusLabel.SetText("Printer not responding (powered off or out of range?)")
				}
				continue
			}
			misses = 0
			a.batteryLabel.SetText(fmt.Sprintf("Battery: %d%%", level))
			if warned {
				warned = false
				a.statusLabel.SetText(fmt.Sprintf("Connected to %s", a.connName))
			}
		}
	}()
}

func (a *App) stopHealthMonitor() {
	if a.healthStop != nil {
		close(a.healthStop)
		a.healthStop = nil
	}
}

func (a *App) disconnect() {
	a.stopHealthMonitor()
	a.cancelBatch.Store(true)
	// Capture and clear references first so the UI updates immediately.
	p := a.printer
	conn := a.rfcommConn
	a.printer = nil
	a.rfcommConn = nil

	// Closing the serial port can block in the OS driver (notably on macOS
	// when the Bluetooth link is already gone). Do it off the UI thread so
	// the app does not freeze.
	if p != nil || conn != nil {
		go func() {
			if p != nil {
				p.Close()
			}
			if conn != nil {
				conn.Close()
			}
		}()
	}

	a.connectBtn.SetText("Connect")
	a.manualConnectBtn.SetText("Connect Port")
	a.setConnectControls(false)
	a.statusLabel.SetText("Disconnected")
	a.batteryLabel.SetText("")
	if !a.printing.Load() {
		a.printBtn.Disable()
	}
}

// ---------------------------------------------------------------------------
// Image tab
// ---------------------------------------------------------------------------

func (a *App) loadImage() {
	fd := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		if reader == nil {
			return
		}
		defer reader.Close()

		img, _, err := image.Decode(reader)
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}

		a.imageImg = img
		a.refreshPreview()
	}, a.window)

	fd.SetFilter(storage.NewExtensionFileFilter([]string{".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp"}))
	fd.Show()
}

// ---------------------------------------------------------------------------
// Printing
// ---------------------------------------------------------------------------

func (a *App) print() {
	// While a batch runs, the Print button becomes "Cancel".
	if a.printing.Load() {
		a.cancelBatch.Store(true)
		a.statusLabel.SetText("Canceling after the current label...")
		a.printBtn.Disable()
		return
	}

	p := a.printer
	if p == nil {
		dialog.ShowError(fmt.Errorf("not connected to printer"), a.window)
		return
	}

	rows := []map[string]string{a.currentRow()}
	if a.csv != nil && a.printAllRows {
		rows = a.csv.Rows
	}

	// Render every label up front so problems show before anything prints.
	now := time.Now()
	jobs := make([][]byte, 0, len(rows))
	for i, row := range rows {
		img, _, err := a.renderLabel(now, row)
		if err != nil {
			if len(rows) > 1 {
				err = fmt.Errorf("row %d: %w", i+1, err)
			}
			dialog.ShowError(err, a.window)
			return
		}
		jobs = append(jobs, tspl.BuildPrintJob(a.labelSize, a.density, a.toMono(img, true), a.copies))
	}

	if len(jobs) > 1 {
		msg := fmt.Sprintf("Print %d labels (one per CSV row)", len(jobs))
		if a.copies > 1 {
			msg += fmt.Sprintf(", %d copies each", a.copies)
		}
		dialog.ShowConfirm("Print batch", msg+"?", func(ok bool) {
			if ok {
				a.startPrintJobs(p, jobs)
			}
		}, a.window)
		return
	}
	a.startPrintJobs(p, jobs)
}

func (a *App) startPrintJobs(p *printer.Printer, jobs [][]byte) {
	if a.printing.Load() {
		return
	}
	a.printing.Store(true)
	a.cancelBatch.Store(false)
	if len(jobs) > 1 {
		a.printBtn.SetText("Cancel")
	} else {
		a.printBtn.Disable()
	}
	copies := a.copies
	go a.runPrintJobs(p, jobs, copies)
}

func (a *App) runPrintJobs(p *printer.Printer, jobs [][]byte, copies int) {
	var err error
	done := 0
	for i, job := range jobs {
		if a.cancelBatch.Load() {
			break
		}
		if len(jobs) > 1 {
			a.statusLabel.SetText(fmt.Sprintf("Printing label %d of %d...", i+1, len(jobs)))
		} else {
			a.statusLabel.SetText("Printing...")
		}
		if err = p.Print(job); err != nil {
			break
		}
		done++
		if i < len(jobs)-1 {
			// Give the printer time to finish before the next label;
			// check for Cancel while waiting.
			wait := time.Duration(copies) * batchGap
			for waited := time.Duration(0); waited < wait && !a.cancelBatch.Load(); waited += 100 * time.Millisecond {
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
	canceled := a.cancelBatch.Load() && done < len(jobs)

	a.printing.Store(false)
	a.printBtn.SetText("Print")
	if a.printer != nil {
		a.printBtn.Enable()
	} else {
		a.printBtn.Disable()
	}

	switch {
	case err != nil:
		a.statusLabel.SetText(fmt.Sprintf("Print error: %v", err))
		dialog.ShowError(err, a.window)
	case canceled:
		a.statusLabel.SetText(fmt.Sprintf("Stopped after %d of %d labels", done, len(jobs)))
	case len(jobs) > 1:
		a.statusLabel.SetText(fmt.Sprintf("Printed %d labels", done))
	default:
		a.statusLabel.SetText("Print complete!")
	}
}
