# Runbook

## Local boot

```bash
# 1. Configure env
cp .env.example .env
# Fill in: GOOGLE_OAUTH_*, GITHUB_OAUTH_*, ANTHROPIC_API_KEY (or OPENAI_API_KEY),
# STRIPE_*, OAUTH_STATE_SECRET (>= 32 random bytes)

# 2. Generate dev JWT keys
make keys

# 3. Bring up everything
make up

# 4. Apply migrations
make migrate-up

# 5. Open
open http://localhost:3000        # web
open http://localhost:8080/healthz  # api
open http://localhost:8081/healthz  # worker
```

## "I enqueued a job and nothing happened"

1. Check the worker is running and connected:
   ```bash
   docker compose logs -f worker
   ```
2. Inspect the stream and pending entries:
   ```bash
   docker compose exec redis redis-cli XINFO STREAM ai_jobs
   docker compose exec redis redis-cli XPENDING ai_jobs lumara-workers
   ```
3. Check the job row directly:
   ```sql
   SELECT id, type, status, attempt, error, started_at, completed_at
     FROM ai_jobs ORDER BY queued_at DESC LIMIT 10;
   ```
4. Audit the lifecycle:
   ```sql
   SELECT type, detail, created_at FROM ai_job_events
    WHERE job_id = '<id>' ORDER BY created_at;
   ```

## "A worker crashed mid-job"

`reclaimLoop` runs every 30s and picks up any message idle > 60s via
`XAUTOCLAIM`. No action required. To force-recover everything immediately:

```bash
docker compose restart worker
```

## DLQ inspection

```bash
docker compose exec redis redis-cli XRANGE ai_jobs_dlq - + COUNT 50
```

To replay one message, copy its envelope and `XADD ai_jobs * e '<json>'`.

## Provider switch

Per-engine providers are env-driven. To flip resumes to OpenAI without a
deploy of the API:

```bash
docker compose exec -e RESUME_PROVIDER=openai worker /app/worker
```

In prod, set the env in your container manifest and roll the worker.

## Stripe webhook locally

```bash
stripe listen --forward-to http://localhost:8080/v1/billing/webhook/stripe
# Use the printed STRIPE_WEBHOOK_SECRET in your .env
```

## Common errors

| Code             | Meaning                                  | Fix                                                              |
| ---------------- | ---------------------------------------- | ---------------------------------------------------------------- |
| `quota_exceeded` | Plan limit hit for the calendar month    | Upgrade plan in `/v1/billing/checkout`                          |
| `rate_limited`   | Per-user/IP per-minute limit             | Back off; check `retry-after` header                            |
| `bad_state`      | OAuth state expired or tampered          | Restart the flow from `/v1/auth/{provider}/start`                |
| `expired_refresh`| Refresh cookie expired (>30d idle)       | User must sign in again                                          |

## Production checklist

- [ ] `OAUTH_STATE_SECRET` is 32+ random bytes, sourced from secret manager
- [ ] JWT private/public keys live in a read-only mount, not the image
- [ ] Stripe webhook secret matches the registered endpoint
- [ ] DB has a read replica or PITR backups
- [ ] Worker replicas ≥ 2 for HA
- [ ] Redis has AOF + persistence configured
- [ ] `/metrics` is scraped by Prometheus
- [ ] Logs ship to a central aggregator (correlation by `rid` + `job_id`)
