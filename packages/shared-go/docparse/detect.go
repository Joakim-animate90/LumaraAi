package docparse

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Magic prefixes. Content sniffing is authoritative: users routinely rename a
// .docx to .pdf, and trusting the extension would hand corrupt bytes to the
// wrong parser and produce a confusing error.
var (
	magicPDF = []byte("%PDF-")
	magicZIP = []byte("PK\x03\x04") // DOCX is a ZIP container
)

// Detect identifies a document's format from its bytes, falling back to the
// filename extension only when the content is inconclusive.
func Detect(data []byte, filename string) Format {
	if f := DetectContent(data); f != FormatUnknown {
		return f
	}
	return DetectExtension(filename)
}

// DetectContent sniffs the format from magic bytes and content shape.
func DetectContent(data []byte) Format {
	if len(data) == 0 {
		return FormatUnknown
	}
	// A PDF header may be preceded by junk in the wild; scan a small prefix.
	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	if bytes.Contains(head, magicPDF) {
		return FormatPDF
	}
	if bytes.HasPrefix(data, magicZIP) {
		// Could be DOCX, XLSX, or any ZIP. Look for the Word document part.
		if bytes.Contains(data, []byte("word/document.xml")) {
			return FormatDOCX
		}
		return FormatUnknown
	}
	if isProbablyText(data) {
		return FormatText
	}
	return FormatUnknown
}

// DetectExtension maps a filename extension to a format.
func DetectExtension(filename string) Format {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".pdf":
		return FormatPDF
	case ".docx":
		return FormatDOCX
	case ".txt", ".md", ".text":
		return FormatText
	default:
		return FormatUnknown
	}
}

// isProbablyText reports whether the bytes look like human-readable text:
// valid UTF-8 with no NUL bytes and few control characters.
func isProbablyText(data []byte) bool {
	sample := data
	if len(sample) > 4096 {
		sample = sample[:4096]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return false
	}
	if !utf8.Valid(sample) {
		return false
	}
	ctrl := 0
	for _, b := range sample {
		if b < 0x09 || (b > 0x0d && b < 0x20) {
			ctrl++
		}
	}
	// Allow a sprinkling of control bytes; more than 1% means binary.
	return ctrl*100 <= len(sample)
}
