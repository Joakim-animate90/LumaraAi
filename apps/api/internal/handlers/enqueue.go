package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
	"github.com/lumara-ai/lumara/apps/api/internal/repo"
	"github.com/lumara-ai/lumara/packages/shared-go/queue"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// enqueueJob is the single path by which an AI job reaches the queue.
//
// It writes the job durably to Postgres first, then publishes to Redis. If the
// publish fails the job is marked failed and the caller gets a 500, because a
// job that exists in the database but not the stream would leave the client
// polling forever.
//
// extra is merged into the 202 response, letting an endpoint return ids the
// client needs immediately (an import returns its résumé id) without changing
// the envelope every other endpoint emits.
func enqueueJob(
	w http.ResponseWriter, r *http.Request,
	jobs *repo.Jobs, q *queue.Client,
	userID uuid.UUID, jobType string,
	input map[string]any, extra map[string]any,
) {
	idem := strings.TrimSpace(r.Header.Get("idempotency-key"))

	j, fresh, err := jobs.Create(r.Context(), userID, jobType, input, idem)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}

	if fresh {
		payload, err := json.Marshal(input)
		if err != nil {
			_ = jobs.MarkFailed(r.Context(), j.ID, "marshal input: "+err.Error(), true)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not encode job input")
			return
		}
		if _, err := q.Enqueue(r.Context(), queue.Envelope{
			JobID:   j.ID,
			Type:    jobType,
			UserID:  userID,
			Payload: payload,
		}); err != nil {
			// The job is durable in Postgres; the recovery sweep can re-enqueue.
			// Surface a 500 so the client retries rather than polling forever.
			_ = jobs.MarkFailed(r.Context(), j.ID, "enqueue: "+err.Error(), false)
			httpx.Error(w, http.StatusInternalServerError, "enqueue_failed", err.Error())
			return
		}
	}

	resp := map[string]any{
		"job_id":   j.ID,
		"status":   j.Status,
		"replayed": !fresh,
		"poll":     "/v1/jobs/" + j.ID.String(),
	}
	for k, v := range extra {
		resp[k] = v
	}
	httpx.JSON(w, http.StatusAccepted, resp)
}

// enqueue adapts the shared path to the résumé-intelligence handler.
func (h *ResumeIntelHandler) enqueue(
	w http.ResponseWriter, r *http.Request,
	userID uuid.UUID, jobType string,
	input map[string]any, extra map[string]any,
) {
	enqueueJob(w, r, h.Jobs, h.Queue, userID, jobType, input, extra)
}

// tryEnqueue is enqueueJob without the response writing, for callers that must
// undo work when queueing fails. Returns the accepted-response body on success.
func tryEnqueue(
	r *http.Request,
	jobs *repo.Jobs, q *queue.Client,
	userID uuid.UUID, jobType string,
	input map[string]any,
) (map[string]any, error) {
	idem := strings.TrimSpace(r.Header.Get("idempotency-key"))

	j, fresh, err := jobs.Create(r.Context(), userID, jobType, input, idem)
	if err != nil {
		return nil, err
	}
	if fresh {
		payload, err := json.Marshal(input)
		if err != nil {
			_ = jobs.MarkFailed(r.Context(), j.ID, "marshal input: "+err.Error(), true)
			return nil, fmt.Errorf("encode job input: %w", err)
		}
		if _, err := q.Enqueue(r.Context(), queue.Envelope{
			JobID:   j.ID,
			Type:    jobType,
			UserID:  userID,
			Payload: payload,
		}); err != nil {
			_ = jobs.MarkFailed(r.Context(), j.ID, "enqueue: "+err.Error(), false)
			return nil, fmt.Errorf("enqueue: %w", err)
		}
	}
	return map[string]any{
		"job_id":   j.ID,
		"status":   j.Status,
		"replayed": !fresh,
		"poll":     "/v1/jobs/" + j.ID.String(),
	}, nil
}

// unmarshalResume decodes stored résumé JSON into the canonical type.
//
// Stored content predates the intelligence schema in most rows, which is fine:
// every legacy field name is unchanged, so old documents decode directly. An
// empty or null content column yields an empty résumé rather than an error, so
// a freshly created placeholder is handled by the caller's IsEmpty check.
func unmarshalResume(raw json.RawMessage, dst *resume.Resume) error {
	if len(raw) == 0 || string(raw) == "null" {
		*dst = resume.Resume{}
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode resume content: %w", err)
	}
	return nil
}
