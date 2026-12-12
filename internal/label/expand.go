package label

// Expanded returns a copy of doc where fn has been applied to every text
// element's text and every barcode's data (used to fill in {{date}} and CSV
// placeholders at preview/print time). Other elements are shared, not copied,
// and the original document is never modified.
func Expanded(doc *Document, fn func(string) string) *Document {
	out := &Document{Elements: make([]Element, 0, len(doc.Elements))}
	for _, el := range doc.Elements {
		switch e := el.(type) {
		case *TextElement:
			c := *e
			c.Text = fn(e.Text)
			out.Elements = append(out.Elements, &c)
		case *BarcodeElement:
			c := *e
			c.Data = fn(e.Data)
			out.Elements = append(out.Elements, &c)
		default:
			out.Elements = append(out.Elements, el)
		}
	}
	return out
}
