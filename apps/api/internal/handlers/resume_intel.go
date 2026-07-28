package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
	"github.com/lumara-ai/lumara/apps/api/internal/quota"
	"github.com/lumara-ai/lumara/apps/api/internal/repo"
	"github.com/lumara-ai/lumara/packages/shared-go/ats"
	"github.com/lumara-ai/lumara/packages/shared-go/docparse"
	"github.com/lumara-ai/lumara/packages/shared-go/logging"
	"github.com/lumara-ai/lumara/packages/shared-go/queue"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// ResumeIntelHandler serves the document-ingest and résumé-intelligence
// endpoints. Document parsing happens synchronously so the user learns
// immediately that their file is corrupt or password-protected; the AI work is
// enqueued, matching the async contract of every other AI endpoint.
type ResumeIntelHandler struct {
	Jobs    *repo.Jobs
	Resumes *repo.Resumes
	Queue   *queue.Client
	Quota   *quota.Enforcer
	Parser  *docparse.Parser
}

// maxUploadBytes bounds the multipart body. Slightly above the parser's own
// per-file limit to leave room for the multipart envelope.
const maxUploadBytes = docparse.MaxFileBytes + (1 << 20)

// ─── POST /v1/resumes/import ──────────────────────────────────────────

// ImportResume ingests an uploaded document and enqueues extraction.
//
// Request: multipart/form-data
//
//	file          (required) the document
//	title         (optional) résumé title
//	optimize      (optional) "true" to run an optimization pass after extraction
//	target_role   (optional) role to optimize toward
func (h *ResumeIntelHandler) ImportResume(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	log := logging.From(r.Context())

	data, filename, err := readUpload(r, "file")
	if err != nil {
		writeUploadError(w, err)
		return
	}

	// Parse before enqueueing: a corrupt file should fail loudly right now,
	// not silently as a dead job the user has to go hunting for.
	doc, err := h.Parser.Parse(r.Context(), data, filename)
	if err != nil {
		log.Info().Err(err).Str("filename", filename).Msg("resume import: parse failed")
		writeParseError(w, err)
		return
	}

	if err := h.Quota.Check(r.Context(), u, "resume_import"); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "quota_exceeded", err.Error())
		return
	}

	form := r.MultipartForm
	title := formValue(form, "title")
	optimize := isTrue(formValue(form, "optimize"))
	targetRole := formValue(form, "target_role")

	// Create the résumé row up front so the client can navigate straight to it
	// and watch the extraction land, rather than polling a job for an id.
	placeholder := title
	if placeholder == "" {
		placeholder = strings.TrimSpace(filename)
		if placeholder == "" {
			placeholder = "Imported résumé"
		}
	}
	created, err := h.Resumes.Create(r.Context(), u.ID, placeholder, map[string]any{})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}

	resp, err := tryEnqueue(r, h.Jobs, h.Queue, u.ID, "resume_import", map[string]any{
		"text":        doc.Text,
		"source_file": filename,
		"pages":       doc.Pages,
		"ocr_used":    doc.OCRUsed,
		"title":       title,
		"resume_id":   created.ID.String(),
		"optimize":    optimize,
		"target_role": targetRole,
	})
	if err != nil {
		// The placeholder exists only to give the client something to navigate
		// to while extraction runs. If the job never queues, nothing will ever
		// fill it, so remove it rather than leaving an empty résumé the user
		// has to clean up by hand.
		if delErr := h.Resumes.Delete(r.Context(), created.ID, u.ID); delErr != nil {
			log.Error().Err(delErr).Str("resume_id", created.ID.String()).
				Msg("failed to remove placeholder résumé after enqueue failure")
		}
		log.Error().Err(err).Msg("resume import: enqueue failed")
		httpx.Error(w, http.StatusInternalServerError, "enqueue_failed",
			"We read your document but could not queue it for processing. Please try again.")
		return
	}

	resp["resume_id"] = created.ID
	resp["document"] = map[string]any{
		"pages": doc.Pages, "ocr_used": doc.OCRUsed, "characters": len(doc.Text),
	}
	httpx.JSON(w, http.StatusAccepted, resp)
}

// ─── POST /v1/ai/resume/tailor ────────────────────────────────────────

type tailorReq struct {
	ResumeID       string         `json:"resume_id,omitempty"`
	Resume         *resume.Resume `json:"resume,omitempty"`
	JobDescription string         `json:"job_description"`
	TargetRole     string         `json:"target_role,omitempty"`
	TargetCompany  string         `json:"target_company,omitempty"`
	// Save writes the tailored résumé back over resume_id; SaveAs creates a new
	// résumé with that title. Both omitted means preview only.
	Save   bool   `json:"save,omitempty"`
	SaveAs string `json:"save_as,omitempty"`
}

// TailorResume matches a résumé against a job description and rewrites it.
func (h *ResumeIntelHandler) TailorResume(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)

	var body tailorReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	if strings.TrimSpace(body.JobDescription) == "" {
		httpx.Error(w, http.StatusBadRequest, "missing_fields", "job_description is required")
		return
	}
	if len(body.JobDescription) > maxJobDescriptionChars {
		httpx.Error(w, http.StatusBadRequest, "job_description_too_long",
			fmt.Sprintf("job_description exceeds %d characters", maxJobDescriptionChars))
		return
	}

	src, rid, err := h.resolveResume(r.Context(), u, body.ResumeID, body.Resume)
	if err != nil {
		writeResumeSourceError(w, err)
		return
	}
	if err := h.Quota.Check(r.Context(), u, "resume_tailor"); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "quota_exceeded", err.Error())
		return
	}

	payload := map[string]any{
		"resume":          src,
		"job_description": body.JobDescription,
		"target_role":     body.TargetRole,
		"target_company":  body.TargetCompany,
		"save_as":         body.SaveAs,
	}
	if body.Save && rid != uuid.Nil {
		payload["resume_id"] = rid.String()
	}
	h.enqueue(w, r, u.ID, "resume_tailor", payload, nil)
}

// ─── POST /v1/ai/resume/analyze ───────────────────────────────────────

type analyzeReq struct {
	ResumeID       string         `json:"resume_id,omitempty"`
	Resume         *resume.Resume `json:"resume,omitempty"`
	JobDescription string         `json:"job_description,omitempty"`
	TargetRole     string         `json:"target_role,omitempty"`
	// Sync returns the deterministic analysis immediately instead of enqueueing
	// a job. Useful for live feedback in the editor, where a 200ms answer beats
	// a richer one that takes 15 seconds.
	Sync bool `json:"sync,omitempty"`
}

// AnalyzeResume scores a résumé for ATS compatibility.
func (h *ResumeIntelHandler) AnalyzeResume(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)

	var body analyzeReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	if len(body.JobDescription) > maxJobDescriptionChars {
		httpx.Error(w, http.StatusBadRequest, "job_description_too_long",
			fmt.Sprintf("job_description exceeds %d characters", maxJobDescriptionChars))
		return
	}

	src, _, err := h.resolveResume(r.Context(), u, body.ResumeID, body.Resume)
	if err != nil {
		writeResumeSourceError(w, err)
		return
	}

	// The synchronous path runs only the deterministic analyzer — no provider
	// call, so it needs no quota and cannot fail on a provider outage.
	if body.Sync {
		httpx.JSON(w, http.StatusOK, ats.Analyze(src, body.JobDescription))
		return
	}

	if err := h.Quota.Check(r.Context(), u, "resume_analysis"); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "quota_exceeded", err.Error())
		return
	}
	h.enqueue(w, r, u.ID, "resume_analysis", map[string]any{
		"resume":          src,
		"job_description": body.JobDescription,
		"target_role":     body.TargetRole,
	}, nil)
}

const maxJobDescriptionChars = 50000

// ─── shared plumbing ──────────────────────────────────────────────────

// errNoResumeSource and friends distinguish the ways résumé resolution fails
// so each maps to the right status code.
var (
	errNoResumeSource = errors.New("provide resume_id or an inline resume")
	errResumeNotFound = errors.New("resume not found")
	errResumeEmpty    = errors.New("resume has no content")
	errBadResumeID    = errors.New("invalid resume_id")
)

// resolveResume loads the résumé to work on, from either a stored id or an
// inline body. Ownership is enforced here so every endpoint gets it right.
func (h *ResumeIntelHandler) resolveResume(ctx context.Context, u httpx.AuthUser, id string, inline *resume.Resume) (*resume.Resume, uuid.UUID, error) {
	if inline != nil {
		r := *inline
		r.Normalize()
		if r.IsEmpty() {
			return nil, uuid.Nil, errResumeEmpty
		}
		return &r, uuid.Nil, nil
	}
	if strings.TrimSpace(id) == "" {
		return nil, uuid.Nil, errNoResumeSource
	}

	rid, err := uuid.Parse(id)
	if err != nil {
		return nil, uuid.Nil, errBadResumeID
	}
	stored, err := h.Resumes.ByID(ctx, rid)
	if err != nil || stored.UserID != u.ID {
		return nil, uuid.Nil, errResumeNotFound
	}

	var r resume.Resume
	if err := unmarshalResume(stored.Content, &r); err != nil {
		return nil, uuid.Nil, fmt.Errorf("stored résumé is unreadable: %w", err)
	}
	r.Normalize()
	if r.IsEmpty() {
		return nil, uuid.Nil, errResumeEmpty
	}
	return &r, rid, nil
}

func writeResumeSourceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoResumeSource):
		httpx.Error(w, http.StatusBadRequest, "missing_fields", err.Error())
	case errors.Is(err, errBadResumeID):
		httpx.Error(w, http.StatusBadRequest, "bad_id", err.Error())
	case errors.Is(err, errResumeNotFound):
		httpx.Error(w, http.StatusNotFound, "no_resume", err.Error())
	case errors.Is(err, errResumeEmpty):
		httpx.Error(w, http.StatusBadRequest, "empty_resume",
			"This résumé has no content yet. Add some details or import a document first.")
	default:
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
	}
}

// writeParseError turns a docparse failure into an actionable message. The
// user can act on every one of these; a generic 500 would leave them stuck.
func writeParseError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, docparse.ErrEmptyFile):
		httpx.Error(w, http.StatusBadRequest, "empty_file",
			"The uploaded file is empty.")
	case errors.Is(err, docparse.ErrFileTooLarge):
		httpx.Error(w, http.StatusRequestEntityTooLarge, "file_too_large",
			fmt.Sprintf("The file is too large. The limit is %d MB.", docparse.MaxFileBytes>>20))
	case errors.Is(err, docparse.ErrUnsupportedFormat):
		httpx.Error(w, http.StatusUnsupportedMediaType, "unsupported_format",
			"Unsupported file type. Upload a PDF.")
	case errors.Is(err, docparse.ErrPasswordProtected):
		httpx.Error(w, http.StatusBadRequest, "password_protected",
			"This PDF is password protected. Remove the password and upload it again.")
	case errors.Is(err, docparse.ErrCorruptDocument):
		httpx.Error(w, http.StatusBadRequest, "corrupt_document",
			"This file could not be read — it may be corrupt. Try re-exporting it as a PDF.")
	case errors.Is(err, docparse.ErrOCRUnavailable):
		httpx.Error(w, http.StatusUnprocessableEntity, "no_text_layer",
			"This PDF contains no selectable text — it looks like a scan or an image. "+
				"Upload a text-based PDF, or export your résumé from the original document.")
	case errors.Is(err, docparse.ErrOCRFailed):
		httpx.Error(w, http.StatusUnprocessableEntity, "ocr_failed",
			"We could not read the text in this scanned document. Try a clearer scan or a text-based PDF.")
	case errors.Is(err, docparse.ErrNoTextFound):
		httpx.Error(w, http.StatusUnprocessableEntity, "no_text_found",
			"No text could be extracted from this document.")
	default:
		httpx.Error(w, http.StatusBadRequest, "parse_failed", "The document could not be processed.")
	}
}

// ─── multipart handling ───────────────────────────────────────────────

var (
	errNoFile       = errors.New("no file uploaded")
	errNotMultipart = errors.New("expected multipart/form-data")
)

// readUpload pulls a single file out of a multipart request. The returned
// bytes are fully buffered — résumés are small, and buffering means no
// temporary file to leak. Nothing touches disk on this path.
func readUpload(r *http.Request, field string) ([]byte, string, error) {
	ct := r.Header.Get("content-type")
	if !strings.HasPrefix(ct, "multipart/form-data") {
		return nil, "", errNotMultipart
	}
	// MaxBytesReader bounds the body before ParseMultipartForm buffers it, so
	// an oversized upload is rejected without consuming memory or disk.
	r.Body = http.MaxBytesReader(nil, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		return nil, "", fmt.Errorf("%w: %v", docparse.ErrFileTooLarge, err)
	}
	// ParseMultipartForm may spill to temp files above its memory threshold;
	// RemoveAll is the documented cleanup and runs on every path below.
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	file, header, err := r.FormFile(field)
	if err != nil {
		return nil, "", errNoFile
	}
	defer file.Close()

	data, err := readAllLimited(file, docparse.MaxFileBytes+1)
	if err != nil {
		return nil, "", err
	}
	if len(data) > docparse.MaxFileBytes {
		return nil, "", docparse.ErrFileTooLarge
	}
	return data, sanitizeFilename(header.Filename), nil
}

func readAllLimited(f multipart.File, limit int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(f, limit))
}

// sanitizeFilename strips any path component a client may have sent. The name
// is only ever stored and echoed back, never used to open a file, but keeping
// it clean means it cannot become a path-traversal vector if that changes.
func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.ReplaceAll(name, "\x00", "")
	if len(name) > 255 {
		name = name[:255]
	}
	return name
}

func writeUploadError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotMultipart):
		httpx.Error(w, http.StatusUnsupportedMediaType, "not_multipart",
			"Send the document as multipart/form-data with a 'file' field.")
	case errors.Is(err, errNoFile):
		httpx.Error(w, http.StatusBadRequest, "no_file",
			"No file was uploaded. Attach the document in the 'file' field.")
	case errors.Is(err, docparse.ErrFileTooLarge):
		httpx.Error(w, http.StatusRequestEntityTooLarge, "file_too_large",
			fmt.Sprintf("The file is too large. The limit is %d MB.", docparse.MaxFileBytes>>20))
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_upload", "The upload could not be read.")
	}
}

func formValue(f *multipart.Form, key string) string {
	if f == nil {
		return ""
	}
	if v := f.Value[key]; len(v) > 0 {
		return strings.TrimSpace(v[0])
	}
	return ""
}

func isTrue(s string) bool {
	switch strings.ToLower(s) {
	case "true", "1", "yes", "on":
		return true
	}
	return false
}
