package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// renderDOCX writes a Word document.
//
// A .docx is an OOXML package: a ZIP holding a few XML parts. Writing the
// minimum valid set directly keeps this dependency-free and, more usefully,
// keeps full control of the markup — Word generators tend to emit tables and
// text boxes for layout, which is exactly what ATS parsers choke on. Every
// line here is a plain paragraph.
func renderDOCX(r *resume.Resume) ([]byte, error) {
	var body strings.Builder

	for _, b := range blocks(r) {
		switch b.kind {
		case blockName:
			body.WriteString(para(b.text, styleOpts{bold: true, sizeHalfPt: 40, spaceAfter: 40}))

		case blockContact:
			body.WriteString(para(b.text, styleOpts{sizeHalfPt: 18, color: "5A5A5A", spaceAfter: 120}))

		case blockRule:
			// A bottom-bordered empty paragraph draws the section divider
			// without a drawing object an ATS would skip.
			body.WriteString(horizontalRule())

		case blockSectionHeading:
			body.WriteString(para(strings.ToUpper(b.text), styleOpts{
				bold: true, sizeHalfPt: 21, spaceBefore: 60, spaceAfter: 60,
			}))

		case blockEntryTitle:
			if b.secondary != "" {
				// Title left, dates right, using a right tab stop at the margin
				// — a real tab, not a table, so the text extracts in order.
				body.WriteString(tabbedPara(b.text, b.secondary))
				continue
			}
			body.WriteString(para(b.text, styleOpts{bold: true, sizeHalfPt: 22, spaceBefore: 80}))

		case blockEntryMeta:
			body.WriteString(para(b.text, styleOpts{italic: true, sizeHalfPt: 18, color: "696969"}))

		case blockBody:
			body.WriteString(para(b.text, styleOpts{sizeHalfPt: 20, spaceAfter: 60}))

		case blockBullet:
			text := b.text
			if b.secondary != "" {
				text += " (" + b.secondary + ")"
			}
			body.WriteString(bulletPara(text))
		}
	}

	documentXML := xmlHeader + `
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>` + body.String() + sectionProperties + `</w:body>
</w:document>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	parts := []struct{ name, content string }{
		{"[Content_Types].xml", contentTypesXML},
		{"_rels/.rels", rootRelsXML},
		{"word/document.xml", documentXML},
		{"word/_rels/document.xml.rels", docRelsXML},
		{"word/styles.xml", stylesXML},
		{"docProps/core.xml", coreProps(r)},
		{"docProps/app.xml", appPropsXML},
	}
	for _, p := range parts {
		w, err := zw.Create(p.name)
		if err != nil {
			return nil, fmt.Errorf("docx: create %s: %w", p.name, err)
		}
		if _, err := w.Write([]byte(p.content)); err != nil {
			return nil, fmt.Errorf("docx: write %s: %w", p.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("docx: finalize: %w", err)
	}
	return buf.Bytes(), nil
}

// styleOpts describes run and paragraph formatting. Sizes are in half-points,
// the OOXML unit; spacing is in twentieths of a point (twips).
type styleOpts struct {
	bold        bool
	italic      bool
	sizeHalfPt  int
	color       string
	spaceBefore int
	spaceAfter  int
}

func (o styleOpts) runProps() string {
	var b strings.Builder
	b.WriteString("<w:rPr>")
	if o.bold {
		b.WriteString("<w:b/>")
	}
	if o.italic {
		b.WriteString("<w:i/>")
	}
	if o.sizeHalfPt > 0 {
		fmt.Fprintf(&b, `<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, o.sizeHalfPt, o.sizeHalfPt)
	}
	if o.color != "" {
		fmt.Fprintf(&b, `<w:color w:val="%s"/>`, o.color)
	}
	b.WriteString("</w:rPr>")
	return b.String()
}

func (o styleOpts) paraProps(extra string) string {
	var b strings.Builder
	b.WriteString("<w:pPr>")
	b.WriteString(extra)
	if o.spaceBefore > 0 || o.spaceAfter > 0 {
		fmt.Fprintf(&b, `<w:spacing w:before="%d" w:after="%d"/>`, o.spaceBefore, o.spaceAfter)
	}
	b.WriteString("</w:pPr>")
	return b.String()
}

func para(text string, o styleOpts) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return "<w:p>" + o.paraProps("") + run(text, o) + "</w:p>"
}

// run emits the text runs for a paragraph, preserving explicit line breaks.
func run(text string, o styleOpts) string {
	var b strings.Builder
	for i, line := range strings.Split(text, "\n") {
		b.WriteString("<w:r>")
		b.WriteString(o.runProps())
		if i > 0 {
			b.WriteString("<w:br/>")
		}
		// xml:space="preserve" stops Word collapsing meaningful whitespace.
		fmt.Fprintf(&b, `<w:t xml:space="preserve">%s</w:t>`, escape(line))
		b.WriteString("</w:r>")
	}
	return b.String()
}

// tabbedPara puts the title on the left and the dates flush right, separated
// by a tab that stops at the right margin.
func tabbedPara(left, right string) string {
	const rightTabTwips = 9360 // 6.5in content width at 1440 twips/inch
	pPr := fmt.Sprintf(
		`<w:tabs><w:tab w:val="right" w:pos="%d"/></w:tabs><w:spacing w:before="80" w:after="0"/>`,
		rightTabTwips)

	bold := styleOpts{bold: true, sizeHalfPt: 22}
	muted := styleOpts{sizeHalfPt: 18, color: "696969"}

	return "<w:p><w:pPr>" + pPr + "</w:pPr>" +
		"<w:r>" + bold.runProps() + `<w:t xml:space="preserve">` + escape(left) + "</w:t></w:r>" +
		"<w:r><w:tab/></w:r>" +
		"<w:r>" + muted.runProps() + `<w:t xml:space="preserve">` + escape(right) + "</w:t></w:r>" +
		"</w:p>"
}

// bulletPara renders a bullet as an indented paragraph with a literal marker
// rather than a numbering definition. Numbering lives in a separate part that
// some ATS text extractors ignore, which would silently drop every bullet's
// marker; a literal character always survives.
func bulletPara(text string) string {
	o := styleOpts{sizeHalfPt: 20, spaceAfter: 40}
	pPr := `<w:ind w:left="360" w:hanging="180"/><w:spacing w:after="40"/>`
	return "<w:p><w:pPr>" + pPr + "</w:pPr>" +
		"<w:r>" + o.runProps() + `<w:t xml:space="preserve">• ` + escape(text) + "</w:t></w:r></w:p>"
}

func horizontalRule() string {
	return `<w:p><w:pPr><w:pBdr>` +
		`<w:bottom w:val="single" w:sz="4" w:space="1" w:color="D2D2D2"/>` +
		`</w:pBdr><w:spacing w:before="120" w:after="60"/></w:pPr></w:p>`
}

// escape XML-encodes text and strips control characters, which are illegal in
// XML 1.0 and would make the document unopenable.
func escape(s string) string {
	var clean strings.Builder
	clean.Grow(len(s))
	for _, r := range s {
		if r == '\t' || r >= 0x20 || r == '\n' {
			clean.WriteRune(r)
		}
	}
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(clean.String()))
	return buf.String()
}

// ─── static OOXML parts ───────────────────────────────────────────────

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`

const contentTypesXML = xmlHeader + `
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
  <Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
  <Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>
  <Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>
</Types>`

const rootRelsXML = xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>
</Relationships>`

const docRelsXML = xmlHeader + `
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`

// stylesXML sets the document default to a common sans-serif face. Calibri and
// Arial are present on effectively every machine, so the file renders as
// intended without embedding fonts.
const stylesXML = xmlHeader + `
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault>
      <w:rPr>
        <w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:cs="Arial"/>
        <w:sz w:val="20"/><w:szCs w:val="20"/>
      </w:rPr>
    </w:rPrDefault>
    <w:pPrDefault>
      <w:pPr><w:spacing w:after="0" w:line="252" w:lineRule="auto"/></w:pPr>
    </w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal">
    <w:name w:val="Normal"/><w:qFormat/>
  </w:style>
</w:styles>`

// sectionProperties sets A4 with 1-inch margins (1440 twips).
const sectionProperties = `
  <w:sectPr>
    <w:pgSz w:w="11906" w:h="16838"/>
    <w:pgMar w:top="1080" w:right="1440" w:bottom="1080" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/>
  </w:sectPr>`

func coreProps(r *resume.Resume) string {
	title, author := "Resume", ""
	if r.Header.Name != "" {
		title = r.Header.Name + " — Resume"
		author = r.Header.Name
	}
	return xmlHeader + `
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties"
                   xmlns:dc="http://purl.org/dc/elements/1.1/">
  <dc:title>` + escape(title) + `</dc:title>
  <dc:creator>` + escape(author) + `</dc:creator>
  <cp:lastModifiedBy>LumaraAI</cp:lastModifiedBy>
</cp:coreProperties>`
}

const appPropsXML = xmlHeader + `
<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties">
  <Application>LumaraAI</Application>
</Properties>`
