-- LumaraAI initial schema
-- Apply with: golang-migrate -path infra/migrations -database "$DATABASE_URL" up

BEGIN;

CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "citext";

-- ─── Plans / roles enum ───────────────────────────────────────────────
CREATE TYPE plan_tier AS ENUM ('free', 'pro', 'premium');
CREATE TYPE user_role AS ENUM ('user', 'admin');
CREATE TYPE oauth_provider AS ENUM ('google', 'github', 'linkedin');

-- ─── Users ────────────────────────────────────────────────────────────
CREATE TABLE users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email           CITEXT UNIQUE NOT NULL,
    display_name    TEXT NOT NULL,
    avatar_url      TEXT,
    role            user_role NOT NULL DEFAULT 'user',
    plan            plan_tier NOT NULL DEFAULT 'free',
    locale          TEXT NOT NULL DEFAULT 'en',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ
);
CREATE INDEX idx_users_plan ON users(plan) WHERE deleted_at IS NULL;

-- ─── OAuth identities ─────────────────────────────────────────────────
CREATE TABLE oauth_accounts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider        oauth_provider NOT NULL,
    provider_sub    TEXT NOT NULL,          -- stable subject from provider
    email           CITEXT,
    -- Encrypted (AES-GCM) provider tokens; nullable because we don't always store them.
    access_token_ct BYTEA,
    refresh_token_ct BYTEA,
    scope           TEXT,
    expires_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_sub)
);
CREATE INDEX idx_oauth_user ON oauth_accounts(user_id);

-- ─── Sessions / refresh tokens ────────────────────────────────────────
CREATE TABLE refresh_tokens (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- argon2id hash of opaque token; we never store the plaintext
    token_hash      TEXT NOT NULL,
    family_id       UUID NOT NULL,          -- rotates as a family, breaks on reuse
    user_agent      TEXT,
    ip              INET,
    issued_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    replaced_by     UUID REFERENCES refresh_tokens(id) ON DELETE SET NULL
);
CREATE INDEX idx_refresh_user ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_family ON refresh_tokens(family_id);
CREATE UNIQUE INDEX idx_refresh_token_hash ON refresh_tokens(token_hash);

-- ─── Resumes ──────────────────────────────────────────────────────────
CREATE TABLE resumes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title           TEXT NOT NULL,
    -- canonical resume structure (sections, bullets, etc.)
    content         JSONB NOT NULL DEFAULT '{}'::jsonb,
    target_role     TEXT,
    target_company  TEXT,
    ats_score       NUMERIC(5,2),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_resumes_user ON resumes(user_id, updated_at DESC);

-- ─── LinkedIn profiles ────────────────────────────────────────────────
CREATE TABLE linkedin_profiles (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    headline        TEXT,
    about           TEXT,
    sections        JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_score      NUMERIC(5,2),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_linkedin_user ON linkedin_profiles(user_id);

-- ─── AI jobs ──────────────────────────────────────────────────────────
CREATE TYPE ai_job_type AS ENUM (
    'resume_generation',
    'resume_optimization',
    'linkedin_optimization',
    'interview_generation',
    'career_report'
);

CREATE TYPE ai_job_status AS ENUM (
    'queued',
    'processing',
    'completed',
    'failed',
    'retrying',
    'dead'
);

CREATE TABLE ai_jobs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type            ai_job_type NOT NULL,
    status          ai_job_status NOT NULL DEFAULT 'queued',
    -- arbitrary input payload (resume id, target role, etc.)
    input           JSONB NOT NULL DEFAULT '{}'::jsonb,
    idempotency_key TEXT,
    provider        TEXT,                   -- e.g. 'openai', 'anthropic'
    model           TEXT,
    attempt         INT NOT NULL DEFAULT 0,
    max_attempts    INT NOT NULL DEFAULT 5,
    error           TEXT,
    queued_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at      TIMESTAMPTZ,
    completed_at    TIMESTAMPTZ,
    UNIQUE (user_id, idempotency_key)
);
CREATE INDEX idx_ai_jobs_user ON ai_jobs(user_id, queued_at DESC);
CREATE INDEX idx_ai_jobs_status ON ai_jobs(status, queued_at) WHERE status IN ('queued','processing','retrying');

-- ─── AI job events (audit / lifecycle) ────────────────────────────────
CREATE TABLE ai_job_events (
    id              BIGSERIAL PRIMARY KEY,
    job_id          UUID NOT NULL REFERENCES ai_jobs(id) ON DELETE CASCADE,
    type            TEXT NOT NULL,           -- queued | started | retried | completed | failed | dead
    detail          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_ai_events_job ON ai_job_events(job_id, created_at);

-- ─── AI outputs ───────────────────────────────────────────────────────
CREATE TABLE ai_outputs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id          UUID NOT NULL REFERENCES ai_jobs(id) ON DELETE CASCADE,
    -- structured output (e.g. optimized resume, generated questions)
    content         JSONB NOT NULL,
    tokens_input    INT,
    tokens_output   INT,
    cost_cents      INT,                     -- estimated cost, our currency
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_outputs_job ON ai_outputs(job_id);

-- ─── Subscriptions / billing ──────────────────────────────────────────
CREATE TYPE sub_status AS ENUM ('active','past_due','canceled','trialing','incomplete');

CREATE TABLE subscriptions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider            TEXT NOT NULL,        -- 'stripe' | 'mpesa'
    provider_sub_id     TEXT NOT NULL,
    plan                plan_tier NOT NULL,
    status              sub_status NOT NULL,
    current_period_end  TIMESTAMPTZ,
    cancel_at           TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_sub_id)
);
CREATE INDEX idx_sub_user ON subscriptions(user_id);

CREATE TABLE billing_events (
    id              BIGSERIAL PRIMARY KEY,
    provider        TEXT NOT NULL,
    event_id        TEXT NOT NULL,            -- e.g. evt_… from Stripe
    type            TEXT NOT NULL,
    payload         JSONB NOT NULL,
    received_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, event_id)
);

-- ─── Usage logs (quota + analytics) ───────────────────────────────────
CREATE TABLE usage_logs (
    id              BIGSERIAL PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    job_id          UUID REFERENCES ai_jobs(id) ON DELETE SET NULL,
    kind            TEXT NOT NULL,            -- matches ai_job_type or 'api_call'
    units           INT NOT NULL DEFAULT 1,
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_usage_user_time ON usage_logs(user_id, created_at DESC);
CREATE INDEX idx_usage_kind_time ON usage_logs(kind, created_at DESC);

-- ─── updated_at trigger ──────────────────────────────────────────────
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN NEW.updated_at = now(); RETURN NEW; END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_users_updated      BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_oauth_updated      BEFORE UPDATE ON oauth_accounts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_resumes_updated    BEFORE UPDATE ON resumes
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_linkedin_updated   BEFORE UPDATE ON linkedin_profiles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_subs_updated       BEFORE UPDATE ON subscriptions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMIT;
