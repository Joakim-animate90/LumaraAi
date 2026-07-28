package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
	"github.com/lumara-ai/lumara/apps/api/internal/repo"
)

type ResumesHandler struct {
	Repo *repo.Resumes
	// Intel handles the multipart upload branch of Create. Optional: when nil,
	// POST /v1/resumes serves JSON only and rejects uploads with a clear error.
	Intel *ResumeIntelHandler
}

type createResumeReq struct {
	Title   string         `json:"title"`
	Content map[string]any `json:"content"`
}

// Create makes a résumé, either from a JSON body (the original behaviour) or
// from an uploaded PDF.
//
// Backward compatibility: a JSON request takes exactly the path it always did.
// The multipart branch is only entered when the client sends
// multipart/form-data, so existing clients are unaffected.
func (h *ResumesHandler) Create(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.Header.Get("content-type"), "multipart/form-data") {
		if h.Intel == nil {
			httpx.Error(w, http.StatusUnsupportedMediaType, "upload_unavailable",
				"Document upload is not enabled on this deployment.")
			return
		}
		// Delegate so upload has one implementation, reachable from both
		// POST /v1/resumes and POST /v1/resumes/import.
		h.Intel.ImportResume(w, r)
		return
	}

	u := httpx.MustUser(r)
	var body createResumeReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	if body.Title == "" {
		body.Title = "Untitled resume"
	}
	res, err := h.Repo.Create(r.Context(), u.ID, body.Title, body.Content)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, res)
}

func (h *ResumesHandler) List(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	out, err := h.Repo.ListForUser(r.Context(), u.ID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"resumes": out})
}

func (h *ResumesHandler) Get(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_id", "invalid id")
		return
	}
	res, err := h.Repo.ByID(r.Context(), id)
	if errors.Is(err, repo.ErrNotFound) || (res != nil && res.UserID != u.ID) {
		httpx.Error(w, http.StatusNotFound, "no_resume", "not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

type updateResumeReq struct {
	Title    *string        `json:"title,omitempty"`
	Content  map[string]any `json:"content"`
	ATSScore *float64       `json:"ats_score,omitempty"`
}

func (h *ResumesHandler) Update(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_id", "invalid id")
		return
	}
	res, err := h.Repo.ByID(r.Context(), id)
	if err != nil || res.UserID != u.ID {
		httpx.Error(w, http.StatusNotFound, "no_resume", "not found")
		return
	}
	var body updateResumeReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	if err := h.Repo.UpdateContent(r.Context(), id, body.Title, body.Content, body.ATSScore); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ResumesHandler) Delete(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_id", "invalid id")
		return
	}
	if err := h.Repo.Delete(r.Context(), id, u.ID); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
