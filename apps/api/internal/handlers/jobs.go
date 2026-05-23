package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
	"github.com/lumara-ai/lumara/apps/api/internal/quota"
	"github.com/lumara-ai/lumara/apps/api/internal/repo"
	"github.com/lumara-ai/lumara/packages/shared-go/queue"
)

type JobsHandler struct {
	Jobs    *repo.Jobs
	Resumes *repo.Resumes
	Queue   *queue.Client
	Quota   *quota.Enforcer
}

// ─── Enqueue: resume optimization ─────────────────────────────────────

type optimizeReq struct {
	ResumeID       string `json:"resume_id"`
	TargetRole     string `json:"target_role"`
	TargetCompany  string `json:"target_company,omitempty"`
	JobDescription string `json:"job_description,omitempty"`
}

func (h *JobsHandler) OptimizeResume(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	var body optimizeReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	if body.ResumeID == "" || body.TargetRole == "" {
		httpx.Error(w, http.StatusBadRequest, "missing_fields", "resume_id and target_role required")
		return
	}
	rid, err := uuid.Parse(body.ResumeID)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_id", "invalid resume_id")
		return
	}
	res, err := h.Resumes.ByID(r.Context(), rid)
	if err != nil || res.UserID != u.ID {
		httpx.Error(w, http.StatusNotFound, "no_resume", "resume not found")
		return
	}
	if err := h.Quota.Check(r.Context(), u, "resume_optimization"); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "quota_exceeded", err.Error())
		return
	}

	var content map[string]any
	_ = json.Unmarshal(res.Content, &content)

	input := map[string]any{
		"resume":          content,
		"target_role":     body.TargetRole,
		"target_company":  body.TargetCompany,
		"job_description": body.JobDescription,
		"resume_id":       res.ID.String(),
	}
	h.enqueue(w, r, u.ID, "resume_optimization", input)
}

// ─── Enqueue: resume generation ───────────────────────────────────────

type generateReq struct {
	Profile    map[string]any `json:"profile"`
	TargetRole string         `json:"target_role"`
	Tone       string         `json:"tone,omitempty"`
}

func (h *JobsHandler) GenerateResume(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	var body generateReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	if body.TargetRole == "" {
		httpx.Error(w, http.StatusBadRequest, "missing_fields", "target_role required")
		return
	}
	if err := h.Quota.Check(r.Context(), u, "resume_generation"); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "quota_exceeded", err.Error())
		return
	}
	h.enqueue(w, r, u.ID, "resume_generation", map[string]any{
		"profile":     body.Profile,
		"target_role": body.TargetRole,
		"tone":        body.Tone,
	})
}

// ─── Enqueue: LinkedIn optimization ───────────────────────────────────

type linkedinReq struct {
	Headline   string         `json:"headline"`
	About      string         `json:"about"`
	Sections   map[string]any `json:"sections"`
	TargetRole string         `json:"target_role"`
}

func (h *JobsHandler) OptimizeLinkedIn(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	var body linkedinReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	if err := h.Quota.Check(r.Context(), u, "linkedin_optimization"); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "quota_exceeded", err.Error())
		return
	}
	h.enqueue(w, r, u.ID, "linkedin_optimization", map[string]any{
		"headline":    body.Headline,
		"about":       body.About,
		"sections":    body.Sections,
		"target_role": body.TargetRole,
	})
}

// ─── Enqueue: interview prep ──────────────────────────────────────────

type interviewReq struct {
	ResumeID   string   `json:"resume_id"`
	TargetRole string   `json:"target_role"`
	Company    string   `json:"company,omitempty"`
	Difficulty string   `json:"difficulty"`
	Topics     []string `json:"topics,omitempty"`
}

func (h *JobsHandler) GenerateInterview(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	var body interviewReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	if body.ResumeID == "" || body.TargetRole == "" {
		httpx.Error(w, http.StatusBadRequest, "missing_fields", "resume_id and target_role required")
		return
	}
	rid, _ := uuid.Parse(body.ResumeID)
	res, err := h.Resumes.ByID(r.Context(), rid)
	if err != nil || res.UserID != u.ID {
		httpx.Error(w, http.StatusNotFound, "no_resume", "resume not found")
		return
	}
	if err := h.Quota.Check(r.Context(), u, "interview_generation"); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "quota_exceeded", err.Error())
		return
	}
	var content map[string]any
	_ = json.Unmarshal(res.Content, &content)
	h.enqueue(w, r, u.ID, "interview_generation", map[string]any{
		"resume":      content,
		"target_role": body.TargetRole,
		"company":     body.Company,
		"difficulty":  body.Difficulty,
		"topics":      body.Topics,
	})
}

// ─── Read: job status + output ────────────────────────────────────────

func (h *JobsHandler) Get(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_id", "invalid id")
		return
	}
	j, err := h.Jobs.ByID(r.Context(), id)
	if errors.Is(err, repo.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "no_job", "job not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if j.UserID != u.ID {
		httpx.Error(w, http.StatusNotFound, "no_job", "job not found")
		return
	}

	resp := map[string]any{"job": j}
	if j.Status == "completed" {
		if out, err := h.Jobs.LatestOutput(r.Context(), id); err == nil {
			resp["output"] = out
		}
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func (h *JobsHandler) List(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	jobs, err := h.Jobs.ListForUser(r.Context(), u.ID, 50)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

// ─── shared enqueue path ──────────────────────────────────────────────

func (h *JobsHandler) enqueue(w http.ResponseWriter, r *http.Request, userID uuid.UUID, jobType string, input map[string]any) {
	idem := strings.TrimSpace(r.Header.Get("idempotency-key"))
	j, fresh, err := h.Jobs.Create(r.Context(), userID, jobType, input, idem)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if fresh {
		payload, _ := json.Marshal(input)
		if _, err := h.Queue.Enqueue(r.Context(), queue.Envelope{
			JobID:   j.ID,
			Type:    jobType,
			UserID:  userID,
			Payload: payload,
		}); err != nil {
			// Job is durable in Postgres; the recovery sweep can re-enqueue.
			// Surface a 500 so the client knows to retry rather than poll forever.
			_ = h.Jobs.MarkFailed(r.Context(), j.ID, "enqueue: "+err.Error(), false)
			httpx.Error(w, http.StatusInternalServerError, "enqueue_failed", err.Error())
			return
		}
	}
	httpx.JSON(w, http.StatusAccepted, map[string]any{
		"job_id":      j.ID,
		"status":      j.Status,
		"replayed":    !fresh,
		"poll":        "/v1/jobs/" + j.ID.String(),
	})
}
