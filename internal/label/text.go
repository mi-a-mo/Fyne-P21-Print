package label

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"nelko-print/internal/fonts"
	"nelko-print/internal/imaging"
)

type TextElement struct {
	Base
	Text     string
	FontSize float64
	FontName string // "" = default font
	Invert   bool
}

func NewText(text string) *TextElement {
	return &TextElement{
		Base:     Base{B: Rect{0, 0, 200, 80}},
		Text:     text,
		FontSize: 24,
	}
}

func (t *TextElement) Raster(scale float64) image.Image {
	w := int(math.Round(t.B.W * scale))
	h := int(math.Round(t.B.H * scale))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	// Transparent background unless inverted (then opaque black box).
	if t.Invert {
		draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{0, 0, 0, 255}}, image.Point{}, draw.Src)
	}
	if t.Text == "" {
		return RenderRotated(img, t.A)
	}

	size := t.FontSize * scale
	face, err := fonts.Face(fonts.Resolve(t.FontName), size, 203)
	if err != nil {
		return RenderRotated(img, t.A)
	}
	defer face.Close()
	fg := color.RGBA{0, 0, 0, 255}
	if t.Invert {
		fg = color.RGBA{255, 255, 255, 255}
	}
	d := &font.Drawer{Dst: img, Src: &image.Uniform{fg}, Face: face}

	metrics := face.Metrics()
	lineH := metrics.Height.Ceil()
	lines := imaging.WrapWordOnly(t.Text, face, w-2)
	y := metrics.Ascent.Ceil()
	for _, line := range lines {
		lw := imaging.MeasureString(face, line)
		x := (w - lw) / 2
		if x < 0 {
			x = 0
		}
		d.Dot = fixed.P(x, y)
		d.DrawString(line)
		y += lineH
	}
	return RenderRotated(img, t.A)
}
