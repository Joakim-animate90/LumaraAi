# LumaraAI — REST API

Base URL (local): `http://localhost:8080`

All authenticated routes require `Authorization: Bearer <access_jwt>`.
Refresh tokens are HttpOnly cookies set by the OAuth callback.

**Every `/v1` route requires a valid token** except these five, which
authenticate by other means:

| Route | How it authenticates |
|---|---|
| `GET /v1/auth/{provider}/start` | none needed — the user has no token yet |
| `GET /v1/auth/{provider}/callback` | signed OAuth `state` parameter |
| `POST /v1/auth/refresh` | HttpOnly refresh cookie |
| `POST /v1/auth/logout` | HttpOnly refresh cookie |
| `POST /v1/billing/webhook/stripe` | Stripe signature |

This is enforced by a test that walks the live route table, so a new route
added outside the authenticated group fails the build.

Access tokens live 15 minutes and are revoked immediately on account deletion
(`token_revoked` → 401), not merely left to expire.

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

## Resume Intelligence

Three workflows converge on one standardized résumé format: create from
scratch (above), import a PDF, or tailor to a job description.

### The standard format

Every résumé — however it was created — uses the same reverse-chronological
structure. It is the only supported layout. Sections render in this order,
separated by horizontal rules (`---`):

```
Contact Information → Professional Summary → Work Experience → Education → Skills
```

Projects, Certifications, Awards, Publications, and Languages may follow
Skills when present. Section headings from an uploaded résumé are normalized
onto these ("Employment History" → Work Experience, "About Me" → Professional
Summary, "Technical Expertise" → Skills, and so on).

Job outputs include a `rendered` field containing this plain-text layout
alongside the structured JSON.

### Import a résumé from a document

```http
POST /v1/resumes/import
Content-Type: multipart/form-data

file          (required)  the document — PDF or plain text
title         (optional)  résumé title; inferred from the content when omitted
optimize      (optional)  "true" to run an AI optimization pass after extraction
target_role   (optional)  role to optimize toward

→ 202 {
    "job_id":    "…",
    "status":    "queued",
    "poll":      "/v1/jobs/{id}",
    "resume_id": "…",                 // created immediately; navigate to it now
    "document":  { "pages": 1, "ocr_used": false, "characters": 2249 }
  }
```

`POST /v1/resumes` also accepts a multipart body and behaves identically — a
JSON body still takes the original path, so existing clients are unaffected.

The document is parsed **synchronously** so a bad file fails immediately with
an actionable error; only the AI extraction is queued. Extraction copies facts
verbatim — it never rewrites or invents. Optimization, when requested, is a
separate pass.

Upload errors:

| Status | `code` | Meaning |
|---|---|---|
| 400 | `empty_file` | The file has no bytes |
| 400 | `no_file` | No `file` field in the request |
| 400 | `corrupt_document` | Unreadable or damaged file |
| 400 | `password_protected` | The PDF requires a password |
| 413 | `file_too_large` | Over the 10 MB limit |
| 415 | `not_multipart` | Wrong content type |
| 415 | `unsupported_format` | Not a supported document type |
| 422 | `no_text_layer` | A scan or image — no selectable text, and OCR is not configured |
| 422 | `ocr_failed` | OCR ran but recovered no text |

### Download a résumé (PDF / DOCX / TXT)

```http
GET /v1/resumes/{id}/export?format=pdf     # also: docx, txt
→ 200  <file bytes>
       content-type: application/pdf
       content-disposition: attachment; filename="ada-lovelace-resume.pdf"
```

Requires the bearer token like every other authenticated route, so a plain
`<a href>` will not work — fetch the bytes and save them client-side.

Both writers emit the same standardized reverse-chronological layout: single
column, real selectable text, standard fonts, no tables or graphics. That is a
deliberate constraint — a visually elaborate résumé an ATS cannot parse is
worse than a plain one. The generated PDF is verified in CI by feeding it back
through our own extractor and asserting every fact survives.

Errors: `bad_format` (400), `no_resume` (404), `empty_resume` (400).

### Tailor a résumé to a job description

```http
POST /v1/ai/resume/tailor
{
  "resume_id": "…",              // or "resume": { …inline… }
  "job_description": "We're looking for …",
  "target_role": "Senior Backend Engineer",
  "target_company": "Stripe",
  "save": false,                 // true overwrites resume_id
  "save_as": "Stripe application" // creates a new résumé instead
}
→ 202 { "job_id": "…", "status": "queued", "poll": "/v1/jobs/{id}" }
```

Omitting both `save` and `save_as` makes this a preview — nothing is written.

The completed job output contains the tailored résumé, the parsed job
requirements, a full ATS analysis, a `changes` list explaining each rewrite,
and `scoreBefore`/`scoreAfter`.

Tailoring rewrites prose and re-emphasizes relevant experience. It never
invents skills, employers, dates, credentials, or metrics. Model output is
verified against the source résumé before it is returned; anything fabricated
is stripped and reported in a `fabrications` field.

### Analyze a résumé (ATS report)

```http
POST /v1/ai/resume/analyze
{
  "resume_id": "…",                 // or "resume": { …inline… }
  "job_description": "…",           // optional
  "sync": true                      // optional — see below
}
```

With `sync: true` the deterministic analysis returns immediately (200, no
provider call, no quota consumed) — suitable for live feedback while editing.
Otherwise the request is queued (202) and the completed job adds AI-written
strengths, improvements, and recommendations.

```json
{
  "atsScore": 91,
  "matchedKeywords": ["go", "kubernetes"],
  "missingKeywords": ["kafka"],
  "recommendedSkills": ["Kafka"],
  "strengths": ["…"],
  "improvements": ["…"],
  "skillsGap": ["…"],
  "sectionCompleteness": { "present": ["…"], "missing": [], "score": 100 },
  "formattingIssues": [
    { "code": "missing_phone", "message": "…", "severity": "medium", "section": "Contact Information" }
  ],
  "breakdown": { "keywordMatch": 82, "completeness": 100, "formatting": 90, "contentQuality": 75 }
}
```

**Who computes the score.** On the async path the model produces `atsScore`,
judging relevance and seniority fit holistically — `scoredBy` is `"model"` and
`scoreRationale` explains the number.

A mechanical analysis always runs alongside it and is passed to the model as
evidence; it also populates `breakdown` (keyword match, completeness,
formatting, content quality), `matchedKeywords`, `missingKeywords`, and
`formattingIssues`, which are never model-generated.

The mechanical score is the fallback: if the provider is unavailable, or the
model returns a score that is missing or outside 0–100, the response carries
the rule-based number and `scoredBy` is `"rules"`. Clients should surface that
distinction — it means the score is mechanical rather than a judgement.

`sync: true` always returns the rule-based analysis only (no `scoredBy`).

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
GET /healthz   # liveness — always public
GET /readyz    # readiness — checks Postgres + Redis, always public
GET /metrics   # Prometheus
```

`/metrics` exposes internal operational detail. Set `METRICS_TOKEN` and
scrapers must send it as a bearer token; leave it unset only when the endpoint
is not reachable from the internet (the API warns at startup in production).

## Error shape

```json
{ "error": "human message", "code": "machine_code", "details": {...} }
```

Common codes: `missing_token`, `bad_token`, `forbidden`, `rate_limited`,
`quota_exceeded`, `bad_json`, `no_resume`, `no_job`, `empty_resume`,
`missing_fields`, plus the upload codes listed under Resume Intelligence.

## Rate limits

- Unauthenticated: 120 req/min per IP
- Authenticated: 60 req/min per user
- AI enqueue rate is additionally bounded by per-plan monthly quota
  (`quota_exceeded` → 402).

### Monthly quotas by plan

| Job | Free | Pro | Premium |
|---|---|---|---|
| `resume_generation` | 3 | 50 | unlimited |
| `resume_optimization` | 3 | 100 | unlimited |
| `resume_import` | 3 | 50 | unlimited |
| `resume_tailor` | 3 | 100 | unlimited |
| `resume_analysis` | 10 | 500 | unlimited |
| `linkedin_optimization` | 1 | 20 | unlimited |
| `interview_generation` | 1 | 20 | unlimited |

`POST /v1/ai/resume/analyze` with `sync: true` makes no provider call and does
not count against quota.
