# LumaraAI

> Clarity for your career. Powered by AI.

A production SaaS that helps users get hired faster:

- ATS-optimized resume generation & optimization
- LinkedIn profile optimization
- Interview preparation (STAR answers)
- Career readiness reports

## Architecture

LumaraAI is a distributed, queue-driven SaaS built as a polyglot monorepo.

```
                              ┌────────────────────┐
                              │     Next.js Web    │
                              │  (App Router, UI)  │
                              └─────────┬──────────┘
                                        │ HTTPS
                                        ▼
                              ┌────────────────────┐
                              │   API Gateway (Go) │
                              │  REST, JWT, RBAC   │
                              └────┬───────────────┘
            ┌──────────────────────┼──────────────────────┐
            ▼                      ▼                      ▼
   ┌─────────────────┐    ┌────────────────┐    ┌──────────────────┐
   │  Auth Service   │    │ Billing Svc    │    │ AI Orchestrator  │
   │ Google/GitHub   │    │ Stripe/M-Pesa  │    │ Enqueues jobs    │
   │ OAuth, JWT      │    │ Quotas         │    │ to Redis Streams │
   └────────┬────────┘    └──────┬─────────┘    └────────┬─────────┘
            │                    │                       │
            ▼                    ▼                       ▼
   ┌─────────────────────────────────────────────────────────────┐
   │                    PostgreSQL (primary store)              │
   └─────────────────────────────────────────────────────────────┘
                                                         │
                                                         ▼
                                           ┌──────────────────────┐
                                           │  Redis Streams Queue │
                                           │  + Consumer Groups   │
                                           │  + DLQ               │
                                           └──────────┬───────────┘
                                                      │
                              ┌───────────────────────┼───────────────────────┐
                              ▼                       ▼                       ▼
                       ┌──────────────┐        ┌──────────────┐        ┌──────────────┐
                       │  Worker N=1  │        │  Worker N=2  │        │  Worker N=K  │
                       │  Go consumer │        │              │        │              │
                       └──────┬───────┘        └──────┬───────┘        └──────┬───────┘
                              │                       │                       │
                              └───────────────────────┴───────────────────────┘
                                                      │
                                                      ▼
                                          ┌──────────────────────┐
                                          │  AI Provider Layer   │
                                          │  OpenAI / Claude     │
                                          └──────────────────────┘
```

## Repo layout

```
LumaraAi/
├── apps/
│   ├── web/                  # Next.js 14 frontend (App Router)
│   ├── api/                  # Go API gateway (REST, auth, billing)
│   └── worker/               # Go worker (consumes Redis streams)
├── packages/
│   ├── shared-go/            # Shared Go libs (queue, db, ai, auth)
│   └── ui/                   # Shared React UI primitives
├── infra/
│   ├── docker/               # Dockerfiles + compose
│   ├── migrations/           # SQL migrations (golang-migrate)
│   └── ci/                   # GitHub Actions
├── docs/
│   ├── architecture.md
│   ├── api.md
│   └── runbook.md
└── README.md
```

## Quickstart

```bash
# 1. Copy env
cp .env.example .env

# 2. Start the stack
docker compose up -d

# 3. Run migrations
make migrate-up

# 4. Open the app
open http://localhost:3000
```

See [docs/architecture.md](docs/architecture.md) for the full architecture and
[docs/api.md](docs/api.md) for the REST surface.

## License

Proprietary. © LumaraAI.
