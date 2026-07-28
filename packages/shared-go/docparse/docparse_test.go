package docparse

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadSample(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "sample-resume.pdf"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return data
}

// ─── Real-PDF extraction ──────────────────────────────────────────────

func TestParse_RealResumePDF(t *testing.T) {
	doc, err := NewParser().Parse(context.Background(), loadSample(t), "sample-resume.pdf")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if doc.Format != FormatPDF {
		t.Errorf("format = %q, want pdf", doc.Format)
	}
	if doc.Pages != 1 {
		t.Errorf("pages = %d, want 1", doc.Pages)
	}
	if doc.OCRUsed {
		t.Error("OCR should not run on a PDF with a text layer")
	}
	if len(doc.Text) < 1000 {
		t.Fatalf("extracted only %d chars, expected a full résumé:\n%s", len(doc.Text), doc.Text)
	}
}

// Section headings must survive extraction intact and on their own lines —
// downstream section detection depends on both.
func TestParse_HeadingsAreIntactAndOnOwnLines(t *testing.T) {
	doc, err := NewParser().Parse(context.Background(), loadSample(t), "sample.pdf")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	lines := map[string]bool{}
	for _, l := range strings.Split(doc.Text, "\n") {
		lines[strings.TrimSpace(l)] = true
	}
	for _, h := range []string{
		"PROFESSIONAL SUMMARY", "WORK EXPERIENCE", "EDUCATION", "CERTIFICATION", "SKILLS",
	} {
		if !lines[h] {
			t.Errorf("heading %q not found on its own line; extracted:\n%s", h, doc.Text)
		}
	}
}

// Regression: letter-spaced headings and kerned pairs were being split by
// synthesized spaces ("EDUCA TION", "A WS"). A broken keyword silently
// destroys ATS matching, so guard every instance we saw.
func TestParse_NoSpuriousIntraWordSpaces(t *testing.T) {
	doc, err := NewParser().Parse(context.Background(), loadSample(t), "sample.pdf")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, bad := range []string{
		"EDUCA TION", "CER TIFICA", "SUMMAR Y", "A WS", "Nair obi", "Pr esent",
		"ef ficient", "tar geted", "lar ge-scale", "Softwar e", "T est-Driven",
		"V ersion", "www .linkedin", "Docker ,",
	} {
		if strings.Contains(doc.Text, bad) {
			t.Errorf("extracted text contains split word %q", bad)
		}
	}
	// And the correctly-joined forms must be present.
	for _, want := range []string{
		"AWS", "Nairobi", "Present", "efficient", "targeted", "large-scale",
		"Software", "Test-Driven", "Version", "Kubernetes", "PostgreSQL",
	} {
		if !strings.Contains(doc.Text, want) {
			t.Errorf("expected keyword %q missing from extraction", want)
		}
	}
}

// Regression: a right-aligned column butted against the preceding text
// ("StartupNairobi"). Genuine layout gaps must still produce a separator.
func TestParse_SeparatesLayoutColumns(t *testing.T) {
	doc, err := NewParser().Parse(context.Background(), loadSample(t), "sample.pdf")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, joined := range []string{"StartupNairobi", "EngineerMar", "platformBarcelona", "EngineerJan"} {
		if strings.Contains(doc.Text, joined) {
			t.Errorf("layout columns run together: %q", joined)
		}
	}
	for _, want := range []string{"Startup Nairobi", "Engineer Mar 2024", "platform Barcelona"} {
		if !strings.Contains(doc.Text, want) {
			t.Errorf("expected separated columns %q; got:\n%s", want, doc.Text)
		}
	}
}

func TestParse_Deterministic(t *testing.T) {
	data := loadSample(t)
	p := NewParser()
	a, err := p.Parse(context.Background(), data, "s.pdf")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	b, err := p.Parse(context.Background(), data, "s.pdf")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if a.Text != b.Text {
		t.Error("extraction is not deterministic across runs")
	}
}

// ─── Validation and error mapping ─────────────────────────────────────

func TestParse_EmptyFile(t *testing.T) {
	_, err := NewParser().Parse(context.Background(), nil, "empty.pdf")
	if !errors.Is(err, ErrEmptyFile) {
		t.Fatalf("err = %v, want ErrEmptyFile", err)
	}
}

func TestParse_OversizedFile(t *testing.T) {
	big := make([]byte, MaxFileBytes+1)
	copy(big, "%PDF-1.4\n")
	_, err := NewParser().Parse(context.Background(), big, "big.pdf")
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("err = %v, want ErrFileTooLarge", err)
	}
}

func TestParse_UnsupportedFormat(t *testing.T) {
	// PNG magic bytes: binary, not a format we handle.
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01}
	_, err := NewParser().Parse(context.Background(), png, "image.png")
	if !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("err = %v, want ErrUnsupportedFormat", err)
	}
}

func TestParse_CorruptPDF(t *testing.T) {
	// Valid header, garbage body — must not panic, must classify as corrupt.
	corrupt := append([]byte("%PDF-1.4\n"), []byte("total garbage not a pdf body")...)
	_, err := NewParser().Parse(context.Background(), corrupt, "broken.pdf")
	if !errors.Is(err, ErrCorruptDocument) {
		t.Fatalf("err = %v, want ErrCorruptDocument", err)
	}
}

func TestParse_TruncatedRealPDF(t *testing.T) {
	// Truncation removes the xref/EOF trailer; extraction must fail cleanly
	// rather than panic out of the upstream lexer.
	data := loadSample(t)
	_, err := NewParser().Parse(context.Background(), data[:len(data)/2], "truncated.pdf")
	if err == nil {
		t.Fatal("expected an error for a truncated PDF")
	}
	if !errors.Is(err, ErrCorruptDocument) && !errors.Is(err, ErrNoTextFound) && !errors.Is(err, ErrOCRUnavailable) {
		t.Fatalf("err = %v, want a classified docparse error", err)
	}
}

// A PDF whose bytes are fine but which carries no text layer (a scan) must
// report that OCR is needed rather than returning an empty résumé.
func TestParse_NoTextLayerWithoutOCR(t *testing.T) {
	_, err := NewParser().Parse(context.Background(), []byte(strings.Repeat("x", 5)+"\n"), "tiny.txt")
	if !errors.Is(err, ErrOCRUnavailable) && !errors.Is(err, ErrNoTextFound) {
		t.Fatalf("err = %v, want ErrOCRUnavailable/ErrNoTextFound for content with no real text", err)
	}
}

// ─── OCR fallback ─────────────────────────────────────────────────────

type stubOCR struct {
	available bool
	text      string
	err       error
}

func (s stubOCR) Available() bool { return s.available }
func (s stubOCR) Recognize(context.Context, []byte) (string, error) {
	return s.text, s.err
}

func TestParse_OCRFallbackRecoversScannedDocument(t *testing.T) {
	recovered := strings.Repeat("Recognized résumé text with plenty of content. ", 10)
	p := NewParser(WithOCR(stubOCR{available: true, text: recovered}))

	// Short text triggers the "no meaningful text" path, standing in for a scan.
	doc, err := p.Parse(context.Background(), []byte("scan\n"), "scan.txt")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !doc.OCRUsed {
		t.Error("OCRUsed should be true when text came from OCR")
	}
	if !strings.Contains(doc.Text, "Recognized") {
		t.Errorf("OCR text not returned: %q", doc.Text)
	}
}

func TestParse_OCRFailurePropagates(t *testing.T) {
	p := NewParser(WithOCR(stubOCR{available: true, err: errors.New("tesseract exploded")}))
	_, err := p.Parse(context.Background(), []byte("scan\n"), "scan.txt")
	if !errors.Is(err, ErrOCRFailed) {
		t.Fatalf("err = %v, want ErrOCRFailed", err)
	}
}

func TestParse_UnavailableOCRIsNotUsed(t *testing.T) {
	p := NewParser(WithOCR(stubOCR{available: false, text: "should never be used"}))
	_, err := p.Parse(context.Background(), []byte("scan\n"), "scan.txt")
	if !errors.Is(err, ErrOCRUnavailable) {
		t.Fatalf("err = %v, want ErrOCRUnavailable", err)
	}
}

func TestNoOCR_IsUnavailable(t *testing.T) {
	if (NoOCR{}).Available() {
		t.Error("NoOCR must report unavailable")
	}
	if _, err := (NoOCR{}).Recognize(context.Background(), nil); !errors.Is(err, ErrOCRUnavailable) {
		t.Errorf("err = %v, want ErrOCRUnavailable", err)
	}
}

// ─── Extensibility ────────────────────────────────────────────────────

type fakeDocx struct{}

func (fakeDocx) Format() Format { return FormatDOCX }
func (fakeDocx) Extract(context.Context, []byte) (*Document, error) {
	return &Document{Text: strings.Repeat("Extracted from DOCX. ", 20), Format: FormatDOCX, Pages: 1}, nil
}

// Adding a format must require only registering an Extractor — this test is
// the executable statement of that contract.
func TestParser_PluggableExtractor(t *testing.T) {
	p := NewParser(WithExtractor(fakeDocx{}))
	docx := append([]byte("PK\x03\x04"), []byte("word/document.xml payload")...)

	doc, err := p.Parse(context.Background(), docx, "resume.docx")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if doc.Format != FormatDOCX || !strings.Contains(doc.Text, "DOCX") {
		t.Errorf("registered extractor not used: %+v", doc)
	}
}

// ─── Format detection ─────────────────────────────────────────────────

func TestDetect_PrefersContentOverExtension(t *testing.T) {
	pdf := []byte("%PDF-1.4\nbody")
	if got := Detect(pdf, "resume.docx"); got != FormatPDF {
		t.Errorf("Detect = %q, want pdf — content must beat a wrong extension", got)
	}
	text := []byte("Just a plain text resume.")
	if got := Detect(text, "resume.pdf"); got != FormatText {
		t.Errorf("Detect = %q, want txt", got)
	}
}

func TestDetect_DOCXNeedsWordPart(t *testing.T) {
	zip := append([]byte("PK\x03\x04"), []byte("xl/workbook.xml")...) // XLSX
	if got := Detect(zip, "book.xlsx"); got == FormatDOCX {
		t.Error("a non-Word ZIP must not be detected as DOCX")
	}
	docx := append([]byte("PK\x03\x04"), []byte("word/document.xml")...)
	if got := Detect(docx, "r.docx"); got != FormatDOCX {
		t.Errorf("Detect = %q, want docx", got)
	}
}

func TestDetect_FallsBackToExtension(t *testing.T) {
	// Binary with no recognizable magic — extension decides.
	blob := []byte{0x00, 0x01, 0x02, 0x03, 0xff, 0xfe}
	if got := Detect(blob, "resume.pdf"); got != FormatPDF {
		t.Errorf("Detect = %q, want pdf from extension", got)
	}
	if got := Detect(blob, "resume.bin"); got != FormatUnknown {
		t.Errorf("Detect = %q, want unknown", got)
	}
}

// ─── Text cleaning ────────────────────────────────────────────────────

func TestCleanText(t *testing.T) {
	in := "Line one\r\n\r\n\r\n\r\nLine two\x00\x07  \n\tTabbed space  "
	got := CleanText(in)

	if strings.Contains(got, "\r") {
		t.Error("carriage returns not normalized")
	}
	if strings.Contains(got, "\x00") || strings.Contains(got, "\x07") {
		t.Error("control characters not stripped")
	}
	if strings.Contains(got, "\n\n\n") {
		t.Errorf("blank-line runs not collapsed: %q", got)
	}
	if strings.Contains(got, " ") {
		t.Error("non-breaking space not normalized")
	}
	if strings.HasSuffix(got, " ") || strings.HasPrefix(got, " ") {
		t.Errorf("not trimmed: %q", got)
	}
	if !strings.Contains(got, "\tTabbed") {
		t.Errorf("tabs should be preserved: %q", got)
	}
}

func TestCleanText_Idempotent(t *testing.T) {
	in := "A\r\n\r\n\r\nB\x01  \n"
	once := CleanText(in)
	if twice := CleanText(once); once != twice {
		t.Errorf("CleanText not idempotent:\n1: %q\n2: %q", once, twice)
	}
}

func TestValidateSize(t *testing.T) {
	if err := ValidateSize(nil); !errors.Is(err, ErrEmptyFile) {
		t.Errorf("empty: err = %v", err)
	}
	if err := ValidateSize([]byte("ok")); err != nil {
		t.Errorf("small file rejected: %v", err)
	}
	if err := ValidateSize(make([]byte, MaxFileBytes+1)); !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("oversized: err = %v", err)
	}
}
