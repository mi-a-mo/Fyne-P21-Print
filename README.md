# Fyne-P21-Print (mi-a-mo fork)
Cross-platform label maker app for the Nelko P21 thermal printer, written in Go using Fyne.

This is a fork of [TylerCode/Fyne-P21-Print](https://github.com/TylerCode/Fyne-P21-Print) (all credit for the original app goes there). This fork adds:

- **More fonts**: 17 built in, plus add your own `.ttf` / `.otf`
- **Date/time stamps**: `{{date}}`, `{{date+7}}`, `{{time}}` and custom formats, filled in when you print
- **Templates**: save a label with its settings and reopen it by name
- **CSV batch printing**: one label per spreadsheet row using `{{ColumnName}}`
- **Bug fixes**: including Windows COM10+ ports and printing the wrong tab ([see changes](#changes-in-140)). The fixes have also been sent upstream.

Developed with AI assistance (Claude) and tested on Windows with a real P21.

<img width="691" height="607" alt="image" src="https://github.com/user-attachments/assets/d9cfd7af-1121-44f5-845a-ff8512c2498d" />

*(Screenshot is from the original app; this fork adds Templates and CSV sections to the left panel and an Insert/Font row on the Text tab.)*

Based on the reverse engineering work from [merlinschumacher/nelko-p21-print](https://github.com/merlinschumacher/nelko-p21-print).

## Quick Start

### Linux
```bash
# One-time setup
./setup.sh

# Run the app
./nelko-print
```

### Windows
1. Get `nelko-print.exe` (see [Getting the Windows .exe](#getting-the-windows-exe))
2. Pair your Nelko P21 via Windows Settings → Bluetooth & devices
3. Run the app. Your printer shows up by name (e.g. "Nelko P21 (COM12)") in the **Bluetooth Printer** list
4. Click **Connect**, then print!

The first time you run it, Windows SmartScreen may warn you because the .exe isn't signed. Click **More info → Run anyway**.

### macOS
```bash
# Build (requires Go 1.22+ and Xcode Command Line Tools: xcode-select --install)
make build-macos

# Run
./nelko-print
```
1. Pair your Nelko P21 via System Settings > Bluetooth
2. Run the app and select your printer (shows up as a `/dev/cu.*` port)
3. Print!

## Supported Platforms

| Platform | Status in this fork | Notes |
|----------|--------|-------|
| Windows (x64) | ✅ Tested with a P21 | Printer listed by Bluetooth name; uses its COM port |
| Linux (x64) | Builds and passes tests, not tested on hardware here | Auto Bluetooth connection via rfcomm |
| macOS (Apple Silicon) | Builds, not tested on hardware here | Paired BT printer appears as a `/dev/cu.*` serial port |

## Prerequisites

### Linux (Ubuntu/Debian/Zorin)
```bash
# Fyne deps
sudo apt install -y libgl1-mesa-dev xorg-dev

# Bluetooth
sudo apt install -y bluez

# Add yourself to dialout group (one-time, then logout/login)
sudo usermod -aG dialout $USER
```

### Windows
- Go 1.22+ (for building from source)
- No additional dependencies for running pre-built exe

### macOS
- Go 1.22+
- Xcode Command Line Tools (`xcode-select --install`) - needed by Fyne (CGO)
- No serial driver needed; macOS exposes the paired BT printer as `/dev/cu.*`

## Getting the Windows .exe

There are no published releases in this fork yet. GitHub builds the app for you:

1. Go to the **Actions** tab → **Release** (left sidebar)
2. Click **Run workflow**, keep the branch on `main`, and click the green **Run workflow** button
3. Wait for the green check (about 5 minutes), open the run, and scroll to **Artifacts**
4. Download **windows-amd64**, unzip it (there's a zip inside the zip), and run `nelko-print.exe`

The same run also builds `linux-amd64` and `macos-arm64`, and it runs `go vet` and the tests first. Artifacts are kept for 90 days.

## Building

### Linux
```bash
make build
# or
go build -o nelko-print ./cmd/nelko-print
```

### Windows (native)
```powershell
go build -o nelko-print.exe ./cmd/nelko-print
```

### Cross-compile Windows from Linux
```bash
# Install cross-compiler first
make install-cross-deps

# Build Windows exe
make build-windows
```

### Build all platforms
```bash
make build-all
```

## Usage

### Linux - The Easy Way

1. **Pair the printer** via your system's Bluetooth settings (one-time setup)
2. **Run the app**: `./nelko-print`
3. **Select your printer** from the dropdown (auto-detects Nelko devices)
4. **Click Connect** - the app will prompt for your password via `pkexec` to establish the Bluetooth connection
5. **Load an image or type text**, then print!

The app automatically handles the RFCOMM connection that previously required manual terminal commands.

### Windows

1. **Pair the printer** via Windows Settings → Bluetooth & devices
2. **Run the app**: `nelko-print.exe`
3. **Select your printer** in the Bluetooth Printer list. It's shown by name with its outgoing COM port (the incoming port Windows also creates is hidden, since it can't print)
4. **Click Connect**. The battery level appears at the bottom right, and the app warns you if the printer stops responding
5. **Print!**

On Windows, paired Bluetooth SPP devices appear as COM ports automatically - no special setup needed. If the list only shows bare COM ports, pick the one Device Manager calls "Standard Serial over Bluetooth link".

### Manual/Advanced Method (Linux)

If you prefer manual control or the auto-connect doesn't work:

```bash
# Pair the printer first (one-time)
bluetoothctl
> scan on
> pair XX:XX:XX:XX:XX:XX
> trust XX:XX:XX:XX:XX:XX
> quit

# Create RFCOMM device manually
sudo rfcomm connect /dev/rfcomm0 XX:XX:XX:XX:XX:XX 1

# Run the app and use "Advanced" section to connect to /dev/rfcomm0
./nelko-print
```

## Features

- **Designer mode (WYSIWYG)**: Place and arrange multiple elements on a visual
  label - text, B/W graphics, barcodes (Aztec/QR/DataMatrix/Code128), and
  shapes. Drag to move, drag the corner handle to resize, drag the top handle
  to rotate in 45-degree steps. Save/load designs as `.nlbl` files and export
  the composed label as PNG.
- **Image printing**: Load PNG, JPG, GIF, BMP, WebP images
- **Text labels**: Type text directly with adjustable font size
- **Orientation**: Horizontal or Vertical text layout
- **Invert**: White-on-black or black-on-white
- **Word wrap options**: Break anywhere or only on spaces
- **Multiple copies**: Print multiple labels at once
- **Density control**: Adjust print darkness
- **Fonts** (v1.4): 17 fonts built in (the Go family plus open-source Atkinson
  Hyperlegible, Bebas Neue, Anton, Courier Prime, Press Start 2P, VT323,
  Permanent Marker). Add your own `.ttf` / `.otf` / `.ttc` with
  **Fonts > Add Font...** (or drop them in the fonts folder: Windows
  `%AppData%\nelko-print\fonts`). Pick fonts on the Text tab and per Designer
  text box.
- **Date/time stamps** (v1.4): `{{date}}`, `{{time}}`, `{{datetime}}`,
  offsets like `{{date+7}}` / `{{date+1mo}}`, and custom formats like
  `{{date:MMM D}}`. Filled in on the preview and again when you print. Use the
  **Insert** dropdown or see **Help > Date, Time & CSV Placeholders**.
- **Templates** (v1.4): Save the current Text or Designer label, with its label
  size, density and copies, under a name and reopen it from the Templates list.
  Stored in `%AppData%\nelko-print\templates` on Windows.
- **CSV batch printing** (v1.4): **Import CSV**, put `{{ColumnName}}` in your
  text or barcode data, preview rows with the arrows, and Print makes one label
  per row (Cancel stops after the current label). Handles Excel's CSV exports
  (BOM, comma/semicolon/tab).

## Using the new features

### Date and time stamps
Type a tag anywhere in Text-tab text, Designer text, or barcode data (or use the **Insert** dropdown):

| Tag | Prints |
|-----|--------|
| `{{date}}` | 12/12/2026 |
| `{{time}}` | 4:05 PM |
| `{{datetime}}` | 12/12/2026 4:05 PM |
| `{{date+7}}` | 7 days from today (also `-3`, `+2w`, `+6mo`, `+1y`) |
| `{{date:MMM D}}` | Dec 12 |
| `{{date+5:YYYY-MM-DD}}` | offset and custom format together |

Format codes: `YYYY YY MMMM MMM MM M DD D dddd ddd HH H hh h mm ss A a`. Put plain words in brackets: `{{date:[Packed] MMM D}}`. Tags are filled in again at the moment you print, so a saved template always prints the current date. Unknown tags are left as-is so typos show on the preview. The full list is also under **Help → Date, Time & CSV Placeholders**.

### Templates
Use the **Templates** row in the left panel: open (folder icon), save (disk icon) or delete (trash icon). Saving captures the current Text or Designer label plus its label size, density and copies. Templates are JSON files in `%AppData%\nelko-print\templates` on Windows (**Templates → Open Templates Folder**). If a template uses a font you don't have, the app tells you and falls back to Go Regular.

### CSV batch printing
1. Make a spreadsheet with a header row (e.g. `Name, Date`) and save it as CSV
2. **Import CSV** in the left panel
3. Put `{{Name}}` (any capitalization) in your text or barcode data, or pick the column from the **Insert** list
4. Use the arrows to preview each row
5. **Print** asks to confirm, then prints one label per row. The button turns into **Cancel** during a batch. Uncheck **Print all rows** to print just the row shown

Labels in a batch are sent 1.5 seconds apart (per copy). If labels get skipped or merged, that gap may need to be longer.

### Fonts
**Fonts → Add Font...** (or the **+** next to the font list) copies a `.ttf`, `.otf` or `.ttc` file into `%AppData%\nelko-print\fonts`. You can also drop files there and use **Fonts → Reload Fonts**. Free fonts: [Google Fonts](https://fonts.google.com) (download a family, then add its static `.ttf` files).

Built-in fonts: Go Regular, Medium, Bold, Italic, Bold Italic, Mono, Mono Bold, Smallcaps, Atkinson Hyperlegible (Regular, Bold), Bebas Neue, Anton, Courier Prime (Regular, Bold), Press Start 2P, VT323, Permanent Marker. Their licenses (SIL Open Font License / Apache 2.0) are in `internal/fonts/bundled/`.

## Roadmap

- Optional debug log (what's sent to the printer and what it replies) before adding more features

## Changes in 1.4.0

Bug fixes:
- Print always prints the tab you're on (it used to print whichever tab last
  updated the preview, e.g. a Designer label while on the Text tab).
- Clearing the text box no longer leaves the old text ready to print.
- The Image tab's threshold/invert no longer affect Text and Designer labels.
- Vertical text orientation no longer rotates the Image tab preview.
- Disconnecting during a print no longer crashes the app.
- Battery reading no longer fails at exactly 10%.
- Windows: COM10 and higher now open (the `\\.\` prefix was added twice).
- Windows: the device list shows the printer's Bluetooth name and only the
  outgoing COM port, in a stable order.
- Windows: the app now notices when the printer stops responding (battery
  check every 15 s while idle) and shows the battery level.
- Linux: `/dev/rfcomm*` detection in the port list actually works.
- `.gitignore` no longer hides new files in `cmd/nelko-print/`.

Other:
- CI runs `go vet` and the tests before building.

## Supported Label Sizes

- 12x40mm
- 14x40mm (default)
- 14x50mm
- 14x75mm
- 15x30mm

## How It Works

The Nelko P21 uses Bluetooth Serial Port Profile (SPP/RFCOMM) for communication.

**On Linux:** The `rfcomm` tool creates a virtual serial device (`/dev/rfcommN`) that the app can write print commands to. The app handles this automatically with privilege escalation.

**On Windows:** Paired Bluetooth SPP devices appear as COM ports automatically. Just select the right COM port and connect.

Both platforms then communicate using TSPL2 print commands over the serial connection.

## Troubleshooting

### Linux

#### "Permission denied" on /dev/rfcomm0
Add yourself to the `dialout` group:
```bash
sudo usermod -aG dialout $USER
```
Then log out and back in.

#### rfcomm command not found
```bash
sudo apt install bluez
```

#### pkexec not working / No authentication agent
Install PolicyKit agent for your desktop:
```bash
# GNOME/Zorin
sudo apt install policykit-1-gnome

# KDE
sudo apt install polkit-kde-agent-1
```

### Windows

#### Can't find COM port
1. Open Device Manager
2. Expand "Ports (COM & LPT)"
3. Look for a Bluetooth-related COM port (may say "Standard Serial over Bluetooth link")
4. Note the COM number (e.g., COM3)

#### Printer paired but no COM port appears
Some Windows versions need you to manually add the Serial Port service:
1. Settings → Bluetooth & devices → Devices
2. Click on your printer → More Bluetooth options
3. COM Ports tab → Add → Outgoing → Select your printer

### General

#### Printer not showing in dropdown
Make sure the printer is paired in your system's Bluetooth settings first. The app only shows devices that are already paired.

#### Connection timeout
1. Make sure the printer is powered on and in range
2. Try re-pairing the printer
3. On Linux, use the manual method with `rfcomm connect` to see detailed error messages

## Credits

- Original app: [TylerCode/Fyne-P21-Print](https://github.com/TylerCode/Fyne-P21-Print)
- Printer protocol reverse engineering: [merlinschumacher/nelko-p21-print](https://github.com/merlinschumacher/nelko-p21-print)
- Bundled fonts: see the license files in `internal/fonts/bundled/`

## License

MIT (same as the original; see `LICENSE`)
