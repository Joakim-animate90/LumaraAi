# LumaraAI — System Architecture

## 1. Goals

- **Async by default** — no AI work blocks an HTTP request.
- **Horizontally scalable** — every service is stateless except Postgres + Redis.
- **OAuth-only auth** — no passwords stored, ever.
- **Replayable jobs** — every AI job is durable, retryable, and traceable.
- **Multi-provider AI** — providers swap behind a single interface.

## 2. Services

### API Gateway (Go, `apps/api`)
- Public REST surface
- JWT auth + RBAC (`free`, `pro`, `premium`, `admin`)
- OAuth callback handler (delegates token exchange to Auth Service module)
- Enqueues AI jobs into Redis Streams
- Stripe & M-Pesa webhooks
- `/healthz`, `/readyz`, `/metrics` (Prometheus)

### Worker Service (Go, `apps/worker`)
- Consumes Redis Stream `ai_jobs` via consumer group `lumara-workers`
- One goroutine pool per job type
- Calls AI provider via `packages/shared-go/ai`
- Writes `ai_outputs`, updates `ai_jobs.status`, emits `ai_job_events`
- Exponential backoff (200ms → 30s) with max 5 retries
- Failed-after-retries → `ai_jobs_dlq` stream

### Frontend (Next.js 14, `apps/web`)
- App Router, RSC where possible
- TailwindCSS + shadcn/ui + Framer Motion
- NextAuth-style OAuth flow that POSTs the OAuth code to the Go API

## 3. Data flow: an AI job

```
POST /v1/resumes/optimize
  → API validates plan/quota
  → INSERT ai_jobs (status='queued', idempotency_key)
  → XADD ai_jobs * payload …
  → 202 Accepted { job_id }

Worker XREADGROUP ai_jobs lumara-workers worker-N
  → UPDATE ai_jobs SET status='processing'
  → INSERT ai_job_events (type='started')
  → AI provider call
  → INSERT ai_outputs (job_id, content)
  → UPDATE ai_jobs SET status='completed'
  → XACK ai_jobs lumara-workers <id>

Client polls GET /v1/jobs/:id  OR  subscribes via SSE /v1/jobs/:id/stream
```

## 4. Queue design (Redis Streams)

Why Redis Streams over a list-based queue:
- Built-in **consumer groups** = at-least-once + horizontal scale.
- **PEL (pending entries list)** = visibility into in-flight work.
- **XCLAIM** = safe reassignment if a worker dies.
- Single dependency we already need (caching, rate-limit, sessions).

Streams:
- `ai_jobs` — primary work stream
- `ai_jobs_dlq` — dead letter, surfaced in the admin UI

State machine:
```
queued → processing → completed
                   ↘ failed → retrying → processing
                                       ↘ dead (DLQ)
```

Idempotency: every enqueue carries an `Idempotency-Key`. The API stores
`(user_id, idempotency_key)` UNIQUE; replays return the existing `job_id`.

## 5. AI Provider abstraction

```go
type Provider interface {
    Name() string
    Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error)
}
```

Implementations: `openai.Provider`, `anthropic.Provider`, `mock.Provider`.
Selection is per-job-type via env (e.g. `RESUME_PROVIDER=anthropic`), so we can
A/B providers without a deploy.

## 6. Auth

OAuth 2.0 (Authorization Code + PKCE) only.

1. Web hits `/api/auth/google/start` → API returns redirect URL with `state` cookie (HttpOnly, SameSite=Lax, signed)
2. Provider redirects to `/api/auth/google/callback?code&state`
3. API validates `state`, exchanges code for tokens server-side
4. API fetches profile, upserts `users` + `oauth_accounts`
5. API issues:
   - **Access JWT** (15 min, RS256, in body)
   - **Refresh token** (30 day, opaque, HttpOnly secure cookie, hashed with argon2 server-side)
6. Session rotation: every refresh issues a new refresh token + revokes the old one (single-use).

Account linking: a logged-in user starting an OAuth flow with `link=1` will
attach the returned account to the existing user if the provider sub is unused.

## 7. Billing

- Stripe is the primary processor.
- `BillingProvider` interface so M-Pesa (and others) can drop in.
- Webhooks are signed-verified, persisted raw to `billing_events`, then
  reduced into `subscriptions` and `usage_logs`.
- Plan enforcement happens at the API gateway *before* enqueue.

## 8. Observability

- **Logs**: zerolog → stdout, structured JSON, trace_id + job_id correlation.
- **Metrics**: Prometheus `/metrics` on every Go service.
- **Tracing**: OpenTelemetry SDK, OTLP exporter (Tempo/Jaeger compatible).
- **Job lifecycle**: every transition is an `ai_job_events` row — that's our
  audit trail and our debugging surface.

## 9. Deployment topology

- All services run as containers (Dockerfiles in `infra/docker`).
- `docker-compose.yml` brings up the full stack locally.
- Production target: any k8s cluster. The compose file is the source of truth
  for which service talks to which.
