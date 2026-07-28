package docparse

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/ledongthuc/pdf"
)

// PDFExtractor pulls text out of PDF documents.
//
// Rather than using the library's flat text dump, it reconstructs lines from
// glyph coordinates. That matters: résumé parsing depends on section headings
// ("WORK EXPERIENCE") landing on their own line, and a flat dump runs headings
// into the following paragraph, which destroys the structure both the
// normalizer and the AI extractor rely on.
type PDFExtractor struct{}

func (e *PDFExtractor) Format() Format { return FormatPDF }

// Tolerances for line reconstruction, in PDF points (1/72 inch).
const (
	// Glyphs whose baselines are within this distance belong to one line.
	// Chosen below single-line leading (~12pt) so adjacent lines stay separate,
	// but above the jitter of superscripts and mixed font sizes.
	lineYTolerance = 3.0

	// Gap thresholds, as a fraction of font size, above which a gap between
	// segments earns a synthesized space.
	//
	// Which one applies depends on whether the page already encodes spaces as
	// real glyphs (see pageEncodesSpaces):
	//
	//   - It does (the common case): the only thing we must add is a separator
	//     between layout blocks — a right-aligned date column against a job
	//     title. Those gaps are enormous, so the bar is high and letter-spaced
	//     headings like "EDUCATION" are never split.
	//   - It does not: every inter-word space has to be inferred from geometry,
	//     so the bar drops to just under the width of a typeset space (~0.25em).
	wordGapEmSparse = 1.50
	wordGapEmDense  = 0.25

	// avgGlyphEm estimates average glyph advance as a fraction of font size,
	// used only when the font provides no width metrics (see segmentWidth).
	// Deliberately generous: overestimating a segment's width shrinks the
	// computed gap, which errs toward joining text rather than splitting a
	// word — a spurious space inside "AWS" would break keyword matching,
	// whereas a missing space between blocks is far less damaging.
	avgGlyphEm = 0.6
)

func (e *PDFExtractor) Extract(ctx context.Context, data []byte) (doc *Document, err error) {
	if len(data) == 0 {
		return nil, ErrEmptyFile
	}
	// The upstream lexer panics on malformed structures instead of returning an
	// error. A user-uploaded file must never take down the worker, so every
	// panic becomes a corrupt-document error.
	defer func() {
		if r := recover(); r != nil {
			doc, err = nil, fmt.Errorf("%w: %v", ErrCorruptDocument, r)
		}
	}()

	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, classifyPDFError(err)
	}

	pages := reader.NumPage()
	if pages <= 0 {
		return nil, ErrNoTextFound
	}

	var b strings.Builder
	for i := 1; i <= pages; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		text, perr := extractPage(reader, i)
		if perr != nil {
			// One damaged page should not discard an otherwise readable résumé.
			continue
		}
		if text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(text)
	}

	clean := CleanText(b.String())
	if clean == "" {
		return nil, ErrNoTextFound
	}
	return &Document{Text: clean, Format: FormatPDF, Pages: pages}, nil
}

// extractPage reconstructs the visual line order of a single page.
func extractPage(reader *pdf.Reader, num int) (text string, err error) {
	defer func() {
		if r := recover(); r != nil {
			text, err = "", fmt.Errorf("%w: page %d: %v", ErrCorruptDocument, num, r)
		}
	}()

	p := reader.Page(num)
	if p.V.IsNull() {
		return "", nil
	}
	content := p.Content()
	if len(content.Text) == 0 {
		return "", nil
	}
	return linesFromGlyphs(content.Text), nil
}

// pageEncodesSpaces reports whether the producer emitted real space glyphs.
// When it did, word breaks are already in the text and we only need to detect
// separations between layout blocks; when it did not, every space must be
// inferred from glyph positions.
func pageEncodesSpaces(runs []pdf.Text) bool {
	for _, r := range runs {
		if strings.Contains(r.S, " ") {
			return true
		}
	}
	return false
}

// segment is one text-showing operation: a group of glyphs the PDF placed at a
// single starting X. Producers split a visual line into several segments
// whenever they apply kerning or move to a new layout block, so segments —
// not glyphs — are the unit at which a gap can mean "insert a space".
type segment struct {
	text     string
	x        float64
	width    float64 // sum of glyph widths; 0 when the font lacks metrics
	fontSize float64
}

// end returns the segment's right edge, estimating width when the font
// provided none.
func (s segment) end() float64 { return s.x + s.effectiveWidth() }

func (s segment) effectiveWidth() float64 {
	if s.width > 0 {
		return s.width
	}
	// No usable metrics (common with embedded subset fonts): approximate from
	// character count. See avgGlyphEm for why this errs high.
	return float64(len([]rune(s.text))) * s.fontSize * avgGlyphEm
}

// linesFromGlyphs reconstructs visual lines from positioned glyph runs.
//
// PDF stores text as runs at (x, y) with no notion of lines, and emission
// order need not match reading order. We bucket runs by baseline, order each
// bucket left-to-right, group them into segments, and join segments with a
// space only where the horizontal gap is too wide to be kerning.
func linesFromGlyphs(runs []pdf.Text) string {
	if len(runs) == 0 {
		return ""
	}

	type line struct {
		y    float64
		runs []pdf.Text
	}
	var lines []*line

	// Sort by descending y first so bucketing walks the page top-to-bottom and
	// each new run only needs to check the most recent line.
	sorted := make([]pdf.Text, len(runs))
	copy(sorted, runs)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Y > sorted[j].Y })

	for _, r := range sorted {
		if r.S == "" {
			continue
		}
		if n := len(lines); n > 0 && absf(lines[n-1].y-r.Y) <= lineYTolerance {
			lines[n-1].runs = append(lines[n-1].runs, r)
			continue
		}
		lines = append(lines, &line{y: r.Y, runs: []pdf.Text{r}})
	}

	gapEm := wordGapEmSparse
	if !pageEncodesSpaces(runs) {
		gapEm = wordGapEmDense
	}

	var b strings.Builder
	for _, ln := range lines {
		// Stable sort keeps the producer's glyph order within a segment, which
		// is what makes grouping by equal X correct.
		sort.SliceStable(ln.runs, func(i, j int) bool { return ln.runs[i].X < ln.runs[j].X })

		if s := renderLine(groupSegments(ln.runs), gapEm); s != "" {
			b.WriteString(s)
			b.WriteString("\n")
		}
	}
	return b.String()
}

// groupSegments collapses consecutive runs sharing a starting X into one
// segment. Libraries that report per-glyph X produce one segment per glyph,
// which is handled identically — the width estimate simply applies per glyph.
func groupSegments(runs []pdf.Text) []segment {
	var segs []segment
	for _, r := range runs {
		if n := len(segs); n > 0 && absf(segs[n-1].x-r.X) < 0.01 {
			segs[n-1].text += r.S
			segs[n-1].width += r.W
			continue
		}
		segs = append(segs, segment{text: r.S, x: r.X, width: r.W, fontSize: r.FontSize})
	}
	return segs
}

// renderLine joins segments, inserting a space only for genuine layout gaps.
// gapEm is the threshold, in ems, chosen by the caller from whether the page
// already encodes literal spaces.
func renderLine(segs []segment, gapEm float64) string {
	var b strings.Builder
	for i, s := range segs {
		if i > 0 {
			prev := segs[i-1]
			threshold := s.fontSize * gapEm
			if threshold <= 0 {
				threshold = 1.0
			}
			gap := s.x - prev.end()
			// Never double up on whitespace the document already encodes.
			if gap > threshold &&
				!strings.HasSuffix(b.String(), " ") && !strings.HasPrefix(s.text, " ") {
				b.WriteString(" ")
			}
		}
		b.WriteString(s.text)
	}
	return strings.TrimSpace(b.String())
}

// classifyPDFError maps upstream errors onto this package's sentinels so the
// HTTP layer can produce an actionable message.
func classifyPDFError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pdf.ErrInvalidPassword) {
		return ErrPasswordProtected
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "password"),
		strings.Contains(msg, "encrypt"):
		// Encrypted with a scheme we cannot open, or needing a user password.
		return ErrPasswordProtected
	case strings.Contains(msg, "not a pdf"),
		strings.Contains(msg, "malformed"),
		strings.Contains(msg, "invalid header"),
		strings.Contains(msg, "missing"):
		return fmt.Errorf("%w: %v", ErrCorruptDocument, err)
	default:
		return fmt.Errorf("%w: %v", ErrCorruptDocument, err)
	}
}

func absf(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
