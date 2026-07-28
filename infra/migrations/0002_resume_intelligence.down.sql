-- Reverse the Resume Intelligence migration.
--
-- PostgreSQL cannot drop a value from an enum, so restoring ai_job_type means
-- rebuilding it. Rows using a removed label would violate the new type, so we
-- delete those jobs first — they are transient work records, not user data.
-- (Their résumés, which are user data, are untouched.)

BEGIN;

ALTER TABLE resumes
    DROP COLUMN IF EXISTS source,
    DROP COLUMN IF EXISTS source_filename,
    DROP COLUMN IF EXISTS ocr_used;

DELETE FROM ai_jobs
 WHERE type IN ('resume_import', 'resume_tailor', 'resume_analysis');

ALTER TYPE ai_job_type RENAME TO ai_job_type_old;

CREATE TYPE ai_job_type AS ENUM (
    'resume_generation',
    'resume_optimization',
    'linkedin_optimization',
    'interview_generation',
    'career_report'
);

ALTER TABLE ai_jobs
    ALTER COLUMN type TYPE ai_job_type USING type::text::ai_job_type;

DROP TYPE ai_job_type_old;

COMMIT;
