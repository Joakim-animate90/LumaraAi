# LumaraAI — REST API

Base URL (local): `http://localhost:8080`

All authenticated routes require `Authorization: Bearer <access_jwt>`.
Refresh tokens are HttpOnly cookies set by the OAuth callback.

## Auth

### Start an OAuth flow
```http
GET /v1/auth/google/start?return_to=https://app.lumara.ai/dashboard
GET /v1/auth/github/start
GET /v1/auth/linkedin/start
```
Redirects the browser to the provider. After consent, the provider redirects
to `/v1/auth/{provider}/callback`, which:
1. validates the signed `state`
2. exchanges the code for tokens server-side
3. upserts the user + oauth_account
4. issues an access JWT (15 min) and refresh cookie (30 days)
5. redirects to `return_to#access_token=<jwt>` so the web app can pick it up

### Refresh
```http
POST /v1/auth/refresh           # cookie-based, no body
→ 200 { "access_token": "…", "expires_at": "…", "user": {...} }
```

### Logout
```http
POST /v1/auth/logout            # revokes refresh, clears cookie
→ 204
```

### Current user
```http
GET /v1/me
→ 200 { "id": "…", "email": "…", "display_name": "…", "plan": "free" }
```

### Update profile
```http
PATCH /v1/me
{ "display_name": "Ada Lovelace" }
→ 200 { ...updated user }
```

### Linked OAuth providers
```http
GET /v1/me/providers
→ 200 { "providers": [ { "provider": "google", "email": "…" } ] }
```

### Delete account
```http
DELETE /v1/me            # soft-deletes the account, revokes all sessions
→ 204
```

## Resumes (CRUD)

```http
POST /v1/resumes
Content-Type: application/json
{ "title": "Senior Backend Resume", "content": { ... } }

GET    /v1/resumes
GET    /v1/resumes/{id}
PUT    /v1/resumes/{id}                  # { "title": "…", "content": {...}, "ats_score": 87 }
                                         # all fields optional; omitted fields are kept
DELETE /v1/resumes/{id}
```

## AI jobs (async, enqueued)

All AI endpoints return `202 Accepted` immediately with a `job_id`:

```json
{ "job_id": "…", "status": "queued", "poll": "/v1/jobs/{id}" }
```

Pass `Idempotency-Key: <unique>` to make retries safe — repeats return the
same `job_id` instead of creating a new job.

### Generate a resume from scratch
```http
POST /v1/ai/resume/generate
{
  "profile": { "name": "Ada", "experience": [...] },
  "target_role": "Senior Platform Engineer",
  "tone": "confident"
}
```

### Optimize an existing resume
```http
POST /v1/ai/resume/optimize
{
  "resume_id": "...",
  "target_role": "Senior Backend Engineer",
  "target_company": "Stripe",
  "job_description": "We're looking for ..."
}
```

### Optimize LinkedIn
```http
POST /v1/ai/linkedin/optimize
{
  "headline": "Software Engineer @ X",
  "about": "...",
  "sections": { "experience": [...] },
  "target_role": "Senior Engineering Manager"
}
```

### Interview prep
```http
POST /v1/ai/interview/generate
{
  "resume_id": "...",
  "target_role": "Staff Engineer",
  "company": "Datadog",
  "difficulty": "staff",
  "topics": ["systems", "leadership"]
}
```

### Poll a job
```http
GET /v1/jobs/{id}
→ {
    "job": { "id": "...", "status": "completed", "completed_at": "..." },
    "output": { ... structured engine output ... }
  }
```

Status values: `queued | processing | retrying | completed | failed | dead`.

### List recent jobs
```http
GET /v1/jobs
→ { "jobs": [...] }
```

## Billing

### Start checkout
```http
POST /v1/billing/checkout
{ "plan": "pro" }
→ 200 { "url": "https://checkout.stripe.com/...", "session_id": "cs_..." }
```

### Stripe webhook
```http
POST /v1/billing/webhook/stripe   # signed by Stripe; no JWT required
```
Reduces subscription/checkout events into `subscriptions` + `users.plan`.

## Operational

```http
GET /healthz   # liveness
GET /readyz    # readiness — checks Postgres + Redis
GET /metrics   # Prometheus
```

## Error shape

```json
{ "error": "human message", "code": "machine_code", "details": {...} }
```

Common codes: `missing_token`, `bad_token`, `forbidden`, `rate_limited`,
`quota_exceeded`, `bad_json`, `no_resume`, `no_job`.

## Rate limits

- Unauthenticated: 120 req/min per IP
- Authenticated: 60 req/min per user
- AI enqueue rate is additionally bounded by per-plan monthly quota
  (`quota_exceeded` → 402).
