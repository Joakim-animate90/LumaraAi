package export

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// PDF layout constants, in millimetres (A4 is 210×297).
const (
	marginX  = 18.0
	marginY  = 16.0
	pageW    = 210.0
	contentW = pageW - 2*marginX

	fontFamily = "Helvetica"
)

// renderPDF writes an ATS-friendly PDF.
//
// Everything is real, selectable text in a single column with standard fonts.
// Multi-column layouts, text inside graphics, and embedded exotic fonts are
// the top causes of ATS mis-parsing, so none are used — the same reason our
// own extractor had to work so hard on the sample résumé.
func renderPDF(r *resume.Resume) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(marginX, marginY, marginX)
	pdf.SetAutoPageBreak(true, marginY)
	// The document title is metadata an ATS may read; keep it meaningful.
	title := "Resume"
	if r.Header.Name != "" {
		title = r.Header.Name + " — Resume"
	}
	pdf.SetTitle(title, true)
	if r.Header.Name != "" {
		pdf.SetAuthor(r.Header.Name, true)
	}
	pdf.AddPage()

	for _, b := range blocks(r) {
		switch b.kind {
		case blockName:
			pdf.SetFont(fontFamily, "B", 20)
			pdf.SetTextColor(17, 17, 17)
			pdf.MultiCell(contentW, 8, tr(b.text), "", "L", false)
			pdf.Ln(1)

		case blockContact:
			pdf.SetFont(fontFamily, "", 9)
			pdf.SetTextColor(90, 90, 90)
			pdf.MultiCell(contentW, 4.6, tr(b.text), "", "L", false)
			pdf.Ln(1)

		case blockRule:
			pdf.Ln(2.5)
			y := pdf.GetY()
			pdf.SetDrawColor(210, 210, 210)
			pdf.SetLineWidth(0.2)
			pdf.Line(marginX, y, pageW-marginX, y)
			pdf.Ln(3)

		case blockSectionHeading:
			pdf.SetFont(fontFamily, "B", 10.5)
			pdf.SetTextColor(17, 17, 17)
			// Letter-spacing is faked with spaces rather than a font feature so
			// the text layer still contains the plain heading for parsers.
			pdf.MultiCell(contentW, 5.4, tr(strings.ToUpper(b.text)), "", "L", false)
			pdf.Ln(1.2)

		case blockEntryTitle:
			// Keep an entry's heading with at least its first line of detail.
			ensureSpace(pdf, 18)
			pdf.SetTextColor(17, 17, 17)
			if b.secondary != "" {
				pdf.SetFont(fontFamily, "", 9)
				dateW := pdf.GetStringWidth(tr(b.secondary)) + 2
				pdf.SetFont(fontFamily, "B", 11)
				startY := pdf.GetY()
				pdf.MultiCell(contentW-dateW, 5.4, tr(b.text), "", "L", false)
				endY := pdf.GetY()
				// Right-align the date against the first line of the title.
				pdf.SetXY(pageW-marginX-dateW, startY)
				pdf.SetFont(fontFamily, "", 9)
				pdf.SetTextColor(105, 105, 105)
				pdf.CellFormat(dateW, 5.4, tr(b.secondary), "", 0, "R", false, 0, "")
				pdf.SetXY(marginX, endY)
			} else {
				pdf.SetFont(fontFamily, "B", 11)
				pdf.MultiCell(contentW, 5.4, tr(b.text), "", "L", false)
			}

		case blockEntryMeta:
			pdf.SetFont(fontFamily, "I", 9)
			pdf.SetTextColor(105, 105, 105)
			pdf.MultiCell(contentW, 4.4, tr(b.text), "", "L", false)

		case blockBody:
			pdf.SetFont(fontFamily, "", 10)
			pdf.SetTextColor(40, 40, 40)
			pdf.MultiCell(contentW, 5, tr(b.text), "", "L", false)
			pdf.Ln(0.8)

		case blockBullet:
			pdf.SetFont(fontFamily, "", 10)
			pdf.SetTextColor(40, 40, 40)
			text := b.text
			if b.secondary != "" {
				text = text + " (" + b.secondary + ")"
			}
			// A hyphen, not a bullet glyph: the standard PDF fonts are
			// Latin-1, and "•" would render as a substitution box.
			indent := 4.0
			pdf.SetX(marginX + indent)
			pdf.MultiCell(contentW-indent, 4.9, tr("-  "+text), "", "L", false)
			pdf.SetX(marginX)
		}
	}

	if err := pdf.Error(); err != nil {
		return nil, fmt.Errorf("render pdf: %w", err)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("write pdf: %w", err)
	}
	return buf.Bytes(), nil
}

// ensureSpace starts a new page when less than h millimetres remain, so an
// entry heading never becomes the last line on a page.
func ensureSpace(pdf *fpdf.Fpdf, h float64) {
	_, pageH := pdf.GetPageSize()
	if pdf.GetY()+h > pageH-marginY {
		pdf.AddPage()
	}
}

// tr maps text into the Latin-1 range the standard PDF fonts support.
//
// fpdf's built-in fonts cannot encode arbitrary Unicode; passing it through
// unchanged silently produces mojibake. Résumés routinely contain typographic
// dashes, curly quotes, and bullets, so those are folded to ASCII equivalents
// rather than dropped — losing an en-dash is invisible, losing a character
// mid-word is not.
var latin1Replacer = strings.NewReplacer(
	"—", "-", "–", "-", "‑", "-", "−", "-",
	"“", "\"", "”", "\"", "„", "\"",
	"‘", "'", "’", "'", "‚", "'",
	"•", "-", "·", "-", "▪", "-", "◦", "-",
	"…", "...",
	"≥", ">=", "≤", "<=", "→", "->", "™", "(TM)", "©", "(c)", "®", "(R)",
	" ", " ", " ", " ", "​", "",
)

func tr(s string) string {
	s = latin1Replacer.Replace(s)
	// Anything still outside Latin-1 cannot be encoded; drop it rather than
	// emit a replacement box.
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r <= 0xFF {
			b.WriteRune(r)
		}
	}
	return b.String()
}
