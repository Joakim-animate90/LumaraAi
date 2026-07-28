package docparse

import "context"

// TextExtractor handles plain-text uploads. It exists mostly so the parser has
// a trivial, dependency-free path to exercise in tests, but users pasting a
// .txt résumé get first-class support for free.
type TextExtractor struct{}

func (e *TextExtractor) Format() Format { return FormatText }

func (e *TextExtractor) Extract(_ context.Context, data []byte) (*Document, error) {
	if len(data) == 0 {
		return nil, ErrEmptyFile
	}
	text := CleanText(string(data))
	if text == "" {
		return nil, ErrNoTextFound
	}
	return &Document{Text: text, Format: FormatText, Pages: 1}, nil
}
