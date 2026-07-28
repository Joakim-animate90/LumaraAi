package docparse

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// NoOCR is the default: OCR is unavailable. Scanned documents then fail with
// ErrOCRUnavailable, which the API surfaces as a clear "this looks like a
// scan" message rather than silently importing an empty résumé.
type NoOCR struct{}

func (NoOCR) Available() bool { return false }

func (NoOCR) Recognize(context.Context, []byte) (string, error) {
	return "", ErrOCRUnavailable
}

// TesseractOCR shells out to the tesseract binary via pdftoppm. It is wired in
// only when OCR_ENABLED is set and both binaries are present, so a deployment
// without them degrades to NoOCR instead of failing at startup.
//
// Kept behind the OCR interface deliberately: swapping in a hosted OCR API
// later means implementing two methods, with no changes anywhere else.
type TesseractOCR struct {
	// TesseractPath and PdftoppmPath default to the binaries on PATH.
	TesseractPath string
	PdftoppmPath  string
	// Language passed to tesseract's -l flag. Defaults to "eng".
	Language string
	// Timeout caps the whole rasterize+recognize pipeline. OCR on a long scan
	// is slow, and an unbounded call would occupy a worker slot indefinitely.
	Timeout time.Duration
	// MaxPages caps how many pages are rasterized. Résumés are 1–3 pages; a
	// 200-page upload must not consume the box.
	MaxPages int
}

// NewTesseractOCR returns a configured backend. It does not verify the
// binaries exist — call Available for that.
func NewTesseractOCR() *TesseractOCR {
	return &TesseractOCR{
		TesseractPath: "tesseract",
		PdftoppmPath:  "pdftoppm",
		Language:      "eng",
		Timeout:       2 * time.Minute,
		MaxPages:      5,
	}
}

func (t *TesseractOCR) tesseract() string {
	if t.TesseractPath != "" {
		return t.TesseractPath
	}
	return "tesseract"
}

func (t *TesseractOCR) pdftoppm() string {
	if t.PdftoppmPath != "" {
		return t.PdftoppmPath
	}
	return "pdftoppm"
}

// Available reports whether both required binaries resolve on this host.
func (t *TesseractOCR) Available() bool {
	if _, err := exec.LookPath(t.tesseract()); err != nil {
		return false
	}
	_, err := exec.LookPath(t.pdftoppm())
	return err == nil
}

// Recognize rasterizes the PDF to PNGs and runs tesseract over each page.
// All temporary files live in a single directory removed on return, so a
// failure part-way through cannot leak files.
func (t *TesseractOCR) Recognize(ctx context.Context, data []byte) (string, error) {
	if !t.Available() {
		return "", ErrOCRUnavailable
	}
	timeout := t.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dir, err := os.MkdirTemp("", "lumara-ocr-*")
	if err != nil {
		return "", fmt.Errorf("%w: temp dir: %v", ErrOCRFailed, err)
	}
	defer os.RemoveAll(dir) // single cleanup point for every temp artifact

	src := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		return "", fmt.Errorf("%w: write input: %v", ErrOCRFailed, err)
	}

	maxPages := t.MaxPages
	if maxPages <= 0 {
		maxPages = 5
	}
	// 200 DPI is the accuracy/speed sweet spot for text-heavy scans.
	raster := exec.CommandContext(ctx, t.pdftoppm(),
		"-png", "-r", "200", "-f", "1", "-l", fmt.Sprint(maxPages),
		src, filepath.Join(dir, "page"))
	var rasterErr bytes.Buffer
	raster.Stderr = &rasterErr
	if err := raster.Run(); err != nil {
		return "", fmt.Errorf("%w: rasterize: %v: %s", ErrOCRFailed, err, rasterErr.String())
	}

	images, err := filepath.Glob(filepath.Join(dir, "page*.png"))
	if err != nil || len(images) == 0 {
		return "", fmt.Errorf("%w: no pages rasterized", ErrOCRFailed)
	}
	sortStrings(images)

	lang := t.Language
	if lang == "" {
		lang = "eng"
	}

	var out strings.Builder
	for _, img := range images {
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("%w: %v", ErrOCRFailed, err)
		}
		// "stdout" tells tesseract to write recognized text to stdout.
		cmd := exec.CommandContext(ctx, t.tesseract(), img, "stdout", "-l", lang)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			// Skip an unreadable page rather than losing the whole document.
			continue
		}
		if s := strings.TrimSpace(stdout.String()); s != "" {
			if out.Len() > 0 {
				out.WriteString("\n")
			}
			out.WriteString(s)
		}
	}

	text := CleanText(out.String())
	if text == "" {
		return "", fmt.Errorf("%w: recognized no text", ErrOCRFailed)
	}
	return text, nil
}

// sortStrings orders page images so page2 precedes page10 for the common
// zero-padded output pdftoppm produces; plain lexical order suffices there.
func sortStrings(xs []string) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}
