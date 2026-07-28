-- Resume Intelligence: PDF import, JD tailoring, and standalone ATS analysis.
--
-- ALTER TYPE ... ADD VALUE is transaction-safe on PostgreSQL 12+ provided the
-- new label is not *used* in the same transaction. We only add labels here;
-- the first INSERT referencing them happens in a later transaction at runtime.

BEGIN;

ALTER TYPE ai_job_type ADD VALUE IF NOT EXISTS 'resume_import';
ALTER TYPE ai_job_type ADD VALUE IF NOT EXISTS 'resume_tailor';
ALTER TYPE ai_job_type ADD VALUE IF NOT EXISTS 'resume_analysis';

-- Provenance for imported résumés. Lets us answer "where did this résumé come
-- from?" without stuffing it into the content JSON, and makes it possible to
-- re-run an import if extraction improves.
ALTER TABLE resumes
    ADD COLUMN IF NOT EXISTS source          TEXT NOT NULL DEFAULT 'manual',
    ADD COLUMN IF NOT EXISTS source_filename TEXT,
    ADD COLUMN IF NOT EXISTS ocr_used        BOOLEAN NOT NULL DEFAULT FALSE;

-- Backfill is unnecessary: the DEFAULT applies to existing rows, and every
-- pre-existing résumé was in fact created manually.

COMMIT;
