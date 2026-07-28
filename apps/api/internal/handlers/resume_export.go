package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
	"github.com/lumara-ai/lumara/packages/shared-go/export"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// ExportResume downloads a résumé as a document.
//
//	GET /v1/resumes/{id}/export?format=pdf|docx|txt
//
// The response is the file itself, with Content-Disposition set so browsers
// save rather than render it.
func (h *ResumeIntelHandler) ExportResume(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)

	format, err := export.ParseFormat(r.URL.Query().Get("format"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_format", err.Error())
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_id", "invalid resume id")
		return
	}
	stored, err := h.Resumes.ByID(r.Context(), id)
	if err != nil || stored.UserID != u.ID {
		// Same response for "missing" and "someone else's" so the endpoint
		// cannot be used to probe which résumé ids exist.
		httpx.Error(w, http.StatusNotFound, "no_resume", "resume not found")
		return
	}

	var doc resume.Resume
	if err := unmarshalResume(stored.Content, &doc); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", "stored résumé is unreadable")
		return
	}
	doc.Normalize()
	if doc.IsEmpty() {
		httpx.Error(w, http.StatusBadRequest, "empty_resume",
			"This résumé has no content yet, so there is nothing to download.")
		return
	}

	data, err := export.Render(&doc, format)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "export_failed", err.Error())
		return
	}

	filename := export.Filename(&doc, format)
	w.Header().Set("content-type", format.ContentType())
	w.Header().Set("content-length", strconv.Itoa(len(data)))
	w.Header().Set("content-disposition", contentDisposition(filename))
	// These bytes are user-specific; never let a shared cache hold them.
	w.Header().Set("cache-control", "private, no-store")
	w.Header().Set("x-content-type-options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// contentDisposition builds the header with both a plain and a UTF-8 filename.
// The plain form is ASCII-only for old clients; the RFC 5987 form carries the
// real name. Quotes and backslashes are stripped so a crafted name cannot
// break out of the quoted string and inject header directives.
func contentDisposition(filename string) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r == '"', r == '\\', r == '\r', r == '\n', r < 0x20:
			return -1
		case r > 0x7E:
			return -1
		default:
			return r
		}
	}, filename)
	if safe == "" {
		safe = "resume"
	}
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`,
		safe, urlEncode(filename))
}

// urlEncode percent-encodes a filename for the RFC 5987 form.
func urlEncode(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range []byte(s) {
		isUnreserved := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_' || c == '~'
		if isUnreserved {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0F])
	}
	return b.String()
}
