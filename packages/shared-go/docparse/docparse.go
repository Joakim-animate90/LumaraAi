// Package docparse turns uploaded résumé documents into plain text.
//
// The package is deliberately format-agnostic at its boundary: callers hand it
// bytes and a filename, and it returns a Document. Adding DOCX support means
// implementing Extractor and registering it — no caller changes.
//
// Every failure mode a user can hit (empty file, corrupt bytes, password
// protection, wrong format, image-only scan with no OCR configured) maps to a
// distinct sentinel error so the HTTP layer can return an actionable message
// instead of a generic 500.
package docparse

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Format identifies a supported input document type.
type Format string

const (
	FormatPDF     Format = "pdf"
	FormatDOCX    Format = "docx"
	FormatText    Format = "txt"
	FormatUnknown Format = "unknown"
)

// Sentinel errors. Callers should compare with errors.Is; the HTTP layer maps
// each to a specific status code and user-facing message.
var (
	ErrEmptyFile         = errors.New("docparse: file is empty")
	ErrUnsupportedFormat = errors.New("docparse: unsupported file type")
	ErrCorruptDocument   = errors.New("docparse: document is corrupt or unreadable")
	ErrPasswordProtected = errors.New("docparse: document is password protected")
	ErrNoTextFound       = errors.New("docparse: no extractable text found")
	ErrFileTooLarge      = errors.New("docparse: file exceeds the size limit")
	ErrOCRFailed         = errors.New("docparse: OCR failed")
	ErrOCRUnavailable    = errors.New("docparse: document has no text layer and OCR is not configured")
)

// MaxFileBytes caps uploads at 10 MB. Résumés are a few hundred KB; anything
// larger is a mistake or an attack, and we reject it before touching a parser.
const MaxFileBytes = 10 << 20

// minMeaningfulChars is the floor below which we treat an extraction as having
// produced nothing useful. A PDF of scanned images typically yields a handful
// of stray glyphs; a real résumé yields thousands of characters.
const minMeaningfulChars = 120

// Document is the result of a successful extraction.
type Document struct {
	Text     string
	Format   Format
	Pages    int
	OCRUsed  bool
	Filename string
}

// Extractor converts raw document bytes into text. Implementations must be
// safe for concurrent use and must not retain the input slice.
type Extractor interface {
	// Format reports the format this extractor handles.
	Format() Format
	// Extract pulls text out of data. It returns a sentinel error from this
	// package for every user-visible failure mode.
	Extract(ctx context.Context, data []byte) (*Document, error)
}

// OCR recognizes text in documents that carry no text layer. It is optional:
// when no implementation is configured, scanned PDFs fail with
// ErrOCRUnavailable rather than silently returning an empty résumé.
type OCR interface {
	// Available reports whether the backend is usable right now. A binary that
	// is not installed should report false rather than failing per-request.
	Available() bool
	// Recognize returns the text found in the document bytes.
	Recognize(ctx context.Context, data []byte) (string, error)
}

// Parser routes documents to the right extractor and applies the OCR fallback.
type Parser struct {
	extractors map[Format]Extractor
	ocr        OCR
}

// Option configures a Parser.
type Option func(*Parser)

// WithOCR attaches an OCR backend used when a document has no text layer.
func WithOCR(o OCR) Option {
	return func(p *Parser) { p.ocr = o }
}

// WithExtractor registers (or replaces) the extractor for a format. This is
// the extension point for DOCX and any future format.
func WithExtractor(e Extractor) Option {
	return func(p *Parser) { p.extractors[e.Format()] = e }
}

// NewParser builds a Parser. PDF and plain text are registered by default.
func NewParser(opts ...Option) *Parser {
	p := &Parser{extractors: map[Format]Extractor{}}
	p.extractors[FormatPDF] = &PDFExtractor{}
	p.extractors[FormatText] = &TextExtractor{}
	for _, o := range opts {
		o(p)
	}
	return p
}

// SupportedFormats lists what this parser can currently handle.
func (p *Parser) SupportedFormats() []Format {
	out := make([]Format, 0, len(p.extractors))
	for f := range p.extractors {
		out = append(out, f)
	}
	return out
}

// Parse validates, routes, extracts, and — when necessary and possible — OCRs
// a document. filename is advisory: format detection prefers content sniffing
// so a mislabeled extension cannot fool us.
func (p *Parser) Parse(ctx context.Context, data []byte, filename string) (*Document, error) {
	if err := ValidateSize(data); err != nil {
		return nil, err
	}

	format := Detect(data, filename)
	ex, ok := p.extractors[format]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedFormat, format)
	}

	doc, err := ex.Extract(ctx, data)
	switch {
	case errors.Is(err, ErrNoTextFound):
		// A valid document with no text layer — a scan. OCR is the only path.
		return p.ocrFallback(ctx, data, filename, format, err)
	case err != nil:
		return nil, err
	}

	doc.Filename = filename
	if !hasMeaningfulText(doc.Text) {
		return p.ocrFallback(ctx, data, filename, format, ErrNoTextFound)
	}
	return doc, nil
}

// ocrFallback attempts OCR, preserving the original cause when OCR is absent
// or fails so the user learns why their upload could not be read.
func (p *Parser) ocrFallback(ctx context.Context, data []byte, filename string, format Format, cause error) (*Document, error) {
	if p.ocr == nil || !p.ocr.Available() {
		return nil, ErrOCRUnavailable
	}
	text, err := p.ocr.Recognize(ctx, data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOCRFailed, err)
	}
	if !hasMeaningfulText(text) {
		return nil, cause
	}
	return &Document{
		Text:     CleanText(text),
		Format:   format,
		OCRUsed:  true,
		Filename: filename,
	}, nil
}

// ValidateSize rejects empty and oversized uploads before any parsing work.
func ValidateSize(data []byte) error {
	if len(data) == 0 {
		return ErrEmptyFile
	}
	if len(data) > MaxFileBytes {
		return fmt.Errorf("%w: %d bytes (limit %d)", ErrFileTooLarge, len(data), MaxFileBytes)
	}
	return nil
}

// hasMeaningfulText reports whether extracted text is substantive enough to be
// a résumé rather than parser noise.
func hasMeaningfulText(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letters++
			if letters >= minMeaningfulChars {
				return true
			}
		}
	}
	return false
}

// CleanText normalizes extracted text for downstream consumption: consistent
// line endings, no control characters, no runs of blank lines, and no trailing
// whitespace. PDF extractors emit all of these artifacts routinely.
func CleanText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '�':
			// Replacement char: a failed glyph decode. Drop it.
		case unicode.IsControl(r):
			// Other control characters carry no meaning in résumé text.
		case unicode.IsSpace(r):
			b.WriteRune(' ') // normalize NBSP and friends
		default:
			b.WriteRune(r)
		}
	}

	lines := strings.Split(b.String(), "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, ln := range lines {
		ln = strings.TrimRight(ln, " \t")
		if strings.TrimSpace(ln) == "" {
			blank++
			if blank > 1 {
				continue // collapse runs of blank lines to one
			}
			out = append(out, "")
			continue
		}
		blank = 0
		out = append(out, ln)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
