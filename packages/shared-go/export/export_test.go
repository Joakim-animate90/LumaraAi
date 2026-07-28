package export

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/lumara-ai/lumara/packages/shared-go/docparse"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

func fixture() *resume.Resume {
	r := &resume.Resume{
		Header: resume.Header{
			Name: "Ada Lovelace", Email: "ada@example.com", Phone: "+254 741 697305",
			Location: "Nairobi, Kenya", LinkedIn: "linkedin.com/in/ada", GitHub: "github.com/ada",
		},
		Summary: "Backend engineer with five years building distributed systems on Kubernetes.",
		Experience: []resume.Experience{
			{Company: "Stawi", Role: "Backend Engineer", Location: "Remote",
				Start: "Mar 2022", End: "Present",
				Bullets: []string{
					"Designed REST and gRPC APIs improving retrieval speed by 15%",
					"Optimized CI/CD pipelines with Docker and Kubernetes",
				}},
			{Company: "Globex", Role: "Engineer", Start: "2018", End: "2022",
				Bullets: []string{"Built an ETL pipeline processing 5TB daily"}},
		},
		Education:      []resume.Education{{School: "Kibabii University", Degree: "BSc", Field: "IT", Year: "2023", GPA: "3.9"}},
		Skills:         []string{"Go", "Python", "Kubernetes", "PostgreSQL", "AWS"},
		Certifications: []resume.Certification{{Name: "AWS Certified Cloud Practitioner", Issuer: "AWS", Issued: "Jun 2025"}},
		Languages:      []resume.Language{{Name: "English", Proficiency: "Native"}},
	}
	r.Normalize()
	return r
}

// ─── Format plumbing ──────────────────────────────────────────────────

func TestParseFormat(t *testing.T) {
	cases := map[string]Format{
		"pdf": FormatPDF, "PDF": FormatPDF, "": FormatPDF,
		"docx": FormatDOCX, "word": FormatDOCX,
		"txt": FormatText, "text": FormatText, " Plain ": FormatText,
	}
	for in, want := range cases {
		got, err := ParseFormat(in)
		if err != nil {
			t.Errorf("ParseFormat(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ParseFormat(%q) = %q, want %q", in, got, want)
		}
	}
	if _, err := ParseFormat("rtf"); err == nil {
		t.Error("expected an error for an unsupported format")
	}
}

func TestContentTypes(t *testing.T) {
	if ct := FormatPDF.ContentType(); ct != "application/pdf" {
		t.Errorf("pdf content type = %q", ct)
	}
	if ct := FormatDOCX.ContentType(); !strings.Contains(ct, "wordprocessingml") {
		t.Errorf("docx content type = %q", ct)
	}
}

func TestFilename(t *testing.T) {
	if got := Filename(fixture(), FormatPDF); got != "ada-lovelace-resume.pdf" {
		t.Errorf("Filename = %q", got)
	}
	if got := Filename(&resume.Resume{}, FormatDOCX); got != "resume.docx" {
		t.Errorf("nameless Filename = %q", got)
	}
	// Names with punctuation must not produce path separators or quotes.
	weird := &resume.Resume{Header: resume.Header{Name: `A/B "C" \D`}}
	got := Filename(weird, FormatPDF)
	for _, bad := range []string{"/", `\`, `"`} {
		if strings.Contains(got, bad) {
			t.Errorf("Filename %q contains unsafe %q", got, bad)
		}
	}
}

func TestRender_RejectsEmptyResume(t *testing.T) {
	if _, err := Render(&resume.Resume{}, FormatPDF); err == nil {
		t.Error("expected an error exporting an empty résumé")
	}
	if _, err := Render(nil, FormatPDF); err == nil {
		t.Error("expected an error exporting nil")
	}
}

func TestRender_DoesNotMutateInput(t *testing.T) {
	r := fixture()
	before := r.Render()
	if _, err := Render(r, FormatPDF); err != nil {
		t.Fatalf("render: %v", err)
	}
	if r.Render() != before {
		t.Error("Render mutated the caller's résumé")
	}
}

// ─── PDF ──────────────────────────────────────────────────────────────

func TestRenderPDF_ProducesValidPDF(t *testing.T) {
	data, err := Render(fixture(), FormatPDF)
	if err != nil {
		t.Fatalf("render pdf: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("output is not a PDF: %q", data[:min(16, len(data))])
	}
	if !bytes.Contains(data, []byte("%%EOF")) {
		t.Error("PDF is missing its EOF marker")
	}
	if len(data) < 1000 {
		t.Errorf("PDF suspiciously small: %d bytes", len(data))
	}
}

// The strongest possible check: feed our own PDF back through the extractor
// that reads user uploads. If a résumé we generate cannot be read by our own
// parser, an ATS will not read it either.
func TestRenderPDF_IsReadableByOurOwnParser(t *testing.T) {
	data, err := Render(fixture(), FormatPDF)
	if err != nil {
		t.Fatalf("render pdf: %v", err)
	}

	doc, err := docparse.NewParser().Parse(context.Background(), data, "export.pdf")
	if err != nil {
		t.Fatalf("our own exported PDF could not be parsed back: %v", err)
	}

	// Every section heading and key fact must survive the round trip.
	for _, want := range []string{
		"Ada Lovelace", "ada@example.com",
		"PROFESSIONAL SUMMARY", "WORK EXPERIENCE", "EDUCATION", "SKILLS",
		"Stawi", "Globex", "Kibabii University",
		"Kubernetes", "PostgreSQL", "gRPC",
		"AWS Certified Cloud Practitioner",
	} {
		if !strings.Contains(doc.Text, want) {
			t.Errorf("round trip lost %q\nextracted:\n%s", want, doc.Text)
		}
	}
}

// Regression guard mirroring the import-side bug: exported text must not
// contain words broken by spurious spaces.
func TestRenderPDF_NoBrokenWordsOnRoundTrip(t *testing.T) {
	data, err := Render(fixture(), FormatPDF)
	if err != nil {
		t.Fatalf("render pdf: %v", err)
	}
	doc, err := docparse.NewParser().Parse(context.Background(), data, "export.pdf")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, bad := range []string{"Kubernet es", "Postgre SQL", "A WS", "EDUCA TION", "SKIL LS"} {
		if strings.Contains(doc.Text, bad) {
			t.Errorf("exported PDF extracts with a broken word %q", bad)
		}
	}
}

func TestRenderPDF_HandlesUnicodeWithoutCorruption(t *testing.T) {
	r := fixture()
	// Typographic characters that the standard PDF fonts cannot encode.
	r.Summary = "Delivered “high-impact” work — 40 % faster… ≥ 3 teams • résumé naïve"
	r.Normalize()

	data, err := Render(r, FormatPDF)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	doc, err := docparse.NewParser().Parse(context.Background(), data, "u.pdf")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// Folded to ASCII equivalents rather than dropped mid-word.
	for _, want := range []string{"high-impact", "faster", "teams", "40"} {
		if !strings.Contains(doc.Text, want) {
			t.Errorf("unicode folding lost %q:\n%s", want, doc.Text)
		}
	}
}

func TestRenderPDF_LongResumePaginates(t *testing.T) {
	r := fixture()
	for i := 0; i < 30; i++ {
		r.Experience = append(r.Experience, resume.Experience{
			Company: "Company " + string(rune('A'+i%26)), Role: "Engineer",
			Start: "2010", End: "2012",
			Bullets: []string{
				strings.Repeat("Delivered measurable impact across systems. ", 4),
				strings.Repeat("Built and operated production services. ", 4),
			},
		})
	}
	r.Normalize()

	data, err := Render(r, FormatPDF)
	if err != nil {
		t.Fatalf("render long résumé: %v", err)
	}
	doc, err := docparse.NewParser().Parse(context.Background(), data, "long.pdf")
	if err != nil {
		t.Fatalf("parse long résumé: %v", err)
	}
	if doc.Pages < 2 {
		t.Errorf("expected multiple pages, got %d", doc.Pages)
	}
}

// ─── DOCX ─────────────────────────────────────────────────────────────

func TestRenderDOCX_IsAValidOOXMLPackage(t *testing.T) {
	data, err := Render(fixture(), FormatDOCX)
	if err != nil {
		t.Fatalf("render docx: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("docx is not a valid ZIP: %v", err)
	}

	// Word refuses to open a package missing any of these parts.
	required := map[string]bool{
		"[Content_Types].xml":          false,
		"_rels/.rels":                  false,
		"word/document.xml":            false,
		"word/_rels/document.xml.rels": false,
		"word/styles.xml":              false,
	}
	for _, f := range zr.File {
		if _, ok := required[f.Name]; ok {
			required[f.Name] = true
		}
	}
	for name, found := range required {
		if !found {
			t.Errorf("docx is missing required part %q", name)
		}
	}
}

func TestRenderDOCX_EveryPartIsWellFormedXML(t *testing.T) {
	data, err := Render(fixture(), FormatDOCX)
	if err != nil {
		t.Fatalf("render docx: %v", err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))

	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".xml") && !strings.HasSuffix(f.Name, ".rels") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		content, _ := io.ReadAll(rc)
		rc.Close()

		// Decode the whole document: malformed XML here means Word shows
		// "the file is corrupt", with no clue why.
		dec := xml.NewDecoder(bytes.NewReader(content))
		for {
			_, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Errorf("%s is not well-formed XML: %v", f.Name, err)
				break
			}
		}
	}
}

func TestRenderDOCX_ContainsResumeContent(t *testing.T) {
	data, err := Render(fixture(), FormatDOCX)
	if err != nil {
		t.Fatalf("render docx: %v", err)
	}
	doc := docxDocumentXML(t, data)

	for _, want := range []string{
		"Ada Lovelace", "ada@example.com",
		"PROFESSIONAL SUMMARY", "WORK EXPERIENCE", "EDUCATION", "SKILLS",
		"Stawi", "Globex", "Kibabii University", "Kubernetes",
		"AWS Certified Cloud Practitioner",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document.xml missing %q", want)
		}
	}
}

// Layout must not rely on tables: many ATS parsers flatten or skip them.
func TestRenderDOCX_UsesNoTables(t *testing.T) {
	data, _ := Render(fixture(), FormatDOCX)
	doc := docxDocumentXML(t, data)
	for _, bad := range []string{"<w:tbl>", "<w:txbxContent", "<w:drawing>"} {
		if strings.Contains(doc, bad) {
			t.Errorf("document uses ATS-hostile element %q", bad)
		}
	}
}

func TestRenderDOCX_EscapesXMLMetacharacters(t *testing.T) {
	r := fixture()
	// A résumé that would break the XML if interpolated naively.
	r.Summary = `Built <systems> & "APIs" with 'tools' -- R&D`
	r.Experience[0].Company = "A & B <Corp>"
	r.Normalize()

	data, err := Render(r, FormatDOCX)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	doc := docxDocumentXML(t, data)

	if strings.Contains(doc, "<systems>") {
		t.Error("raw angle brackets were not escaped — this produces a corrupt document")
	}
	if !strings.Contains(doc, "&amp;") || !strings.Contains(doc, "&lt;systems&gt;") {
		t.Errorf("expected escaped entities in document.xml")
	}
	// And the whole package must still parse.
	TestRenderDOCX_EveryPartIsWellFormedXML(t)
}

func TestRenderDOCX_StripsControlCharacters(t *testing.T) {
	r := fixture()
	r.Summary = "Clean\x00text\x07with\x1Fcontrols"
	r.Normalize()

	data, err := Render(r, FormatDOCX)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	// Illegal XML control characters would make Word reject the file.
	doc := docxDocumentXML(t, data)
	for _, bad := range []string{"\x00", "\x07", "\x1F"} {
		if strings.Contains(doc, bad) {
			t.Errorf("control character %q survived into the document", bad)
		}
	}
}

// ─── Text ─────────────────────────────────────────────────────────────

func TestRenderText_MatchesCanonicalRendering(t *testing.T) {
	r := fixture()
	data, err := Render(r, FormatText)
	if err != nil {
		t.Fatalf("render text: %v", err)
	}
	if string(data) != r.Render() {
		t.Error("text export diverges from the canonical rendering")
	}
	if !strings.Contains(string(data), "\n---\n") {
		t.Error("text export missing the standard section dividers")
	}
}

// ─── Consistency between formats ──────────────────────────────────────

// PDF and DOCX are produced by different writers; a change to one must not
// silently drop content from the other.
func TestExports_CarryTheSameFacts(t *testing.T) {
	r := fixture()

	pdfBytes, err := Render(r, FormatPDF)
	if err != nil {
		t.Fatalf("pdf: %v", err)
	}
	pdfDoc, err := docparse.NewParser().Parse(context.Background(), pdfBytes, "x.pdf")
	if err != nil {
		t.Fatalf("parse pdf: %v", err)
	}
	docxBytes, err := Render(r, FormatDOCX)
	if err != nil {
		t.Fatalf("docx: %v", err)
	}
	docxText := docxDocumentXML(t, docxBytes)

	for _, fact := range []string{
		"Ada Lovelace", "Stawi", "Globex", "Kibabii University",
		"Kubernetes", "PostgreSQL", "AWS Certified Cloud Practitioner",
	} {
		if !strings.Contains(pdfDoc.Text, fact) {
			t.Errorf("PDF export missing %q", fact)
		}
		if !strings.Contains(docxText, fact) {
			t.Errorf("DOCX export missing %q", fact)
		}
	}
}

func TestExports_AreDeterministic(t *testing.T) {
	r := fixture()
	for _, f := range []Format{FormatDOCX, FormatText} {
		a, err := Render(r, f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		b, _ := Render(r, f)
		if !bytes.Equal(a, b) {
			t.Errorf("%s export is not deterministic", f)
		}
	}
}

// ─── helpers ──────────────────────────────────────────────────────────

func docxDocumentXML(t *testing.T, data []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open docx: %v", err)
	}
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open document.xml: %v", err)
		}
		defer rc.Close()
		b, _ := io.ReadAll(rc)
		return string(b)
	}
	t.Fatal("document.xml not found in package")
	return ""
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
