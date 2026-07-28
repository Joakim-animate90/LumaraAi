"use client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiDownload, apiFetch, apiUpload } from "./client";
import type {
  AIJob,
  ATSAnalysis,
  ExportFormat,
  ImportResponse,
  ImportResult,
  InterviewOutput,
  JobEnvelope,
  LinkedAccount,
  LinkedInOptimizationOutput,
  Resume,
  ResumeAnalysis,
  ResumeContent,
  ResumeOptimizationOutput,
  TailorResult,
  User,
} from "./types";

// ─── Me ───────────────────────────────────────────────────────────────
export const useMe = () =>
  useQuery<User>({
    queryKey: ["me"],
    queryFn: () => apiFetch<User>("/v1/me"),
    retry: false,
  });

export function useUpdateMe() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (patch: { display_name: string }) =>
      apiFetch<User>("/v1/me", { method: "PATCH", body: patch }),
    onSuccess: (user) => qc.setQueryData(["me"], user),
  });
}

export const useLinkedAccounts = () =>
  useQuery({
    queryKey: ["me", "providers"],
    queryFn: () =>
      apiFetch<{ providers: LinkedAccount[] }>("/v1/me/providers").then(
        (r) => r.providers ?? [],
      ),
  });

export function useDeleteAccount() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiFetch<void>("/v1/me", { method: "DELETE" }),
    onSuccess: () => qc.clear(),
  });
}

// ─── Resumes ──────────────────────────────────────────────────────────
export const useResumes = () =>
  useQuery({
    queryKey: ["resumes"],
    queryFn: () => apiFetch<{ resumes: Resume[] }>("/v1/resumes").then((r) => r.resumes ?? []),
  });

export const useResume = (id?: string) =>
  useQuery({
    queryKey: ["resumes", id],
    queryFn: () => apiFetch<Resume>(`/v1/resumes/${id}`),
    enabled: !!id,
  });

export function useCreateResume() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { title?: string; content?: ResumeContent }) =>
      apiFetch<Resume>("/v1/resumes", {
        method: "POST",
        body: { title: input.title ?? "Untitled resume", content: input.content ?? {} },
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resumes"] }),
  });
}

export function useUpdateResume(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (patch: { title?: string; content?: ResumeContent; ats_score?: number | null }) =>
      apiFetch<void>(`/v1/resumes/${id}`, { method: "PUT", body: patch }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["resumes", id] });
      qc.invalidateQueries({ queryKey: ["resumes"] });
    },
  });
}

export function useDeleteResume() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiFetch<void>(`/v1/resumes/${id}`, { method: "DELETE" }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resumes"] }),
  });
}

// ─── Jobs ─────────────────────────────────────────────────────────────
export const useJobs = () =>
  useQuery({
    queryKey: ["jobs"],
    queryFn: () => apiFetch<{ jobs: AIJob[] }>("/v1/jobs").then((r) => r.jobs ?? []),
    refetchInterval: 5000,
  });

export const useJob = (id?: string) =>
  useQuery({
    queryKey: ["jobs", id],
    queryFn: () => apiFetch<{ job: AIJob; output?: unknown }>(`/v1/jobs/${id}`),
    enabled: !!id,
    refetchInterval: (q) => {
      const status = (q.state.data as any)?.job?.status;
      return status && !["completed", "failed", "dead"].includes(status) ? 1500 : false;
    },
  });

// ─── AI enqueue mutations ─────────────────────────────────────────────
export function useEnqueueResumeOptimize() {
  return useMutation({
    mutationFn: (body: {
      resume_id: string;
      target_role: string;
      target_company?: string;
      job_description?: string;
    }) =>
      apiFetch<JobEnvelope>("/v1/ai/resume/optimize", {
        method: "POST",
        body,
        headers: { "idempotency-key": `opt:${body.resume_id}:${Date.now()}` },
      }),
  });
}

export function useEnqueueResumeGenerate() {
  return useMutation({
    mutationFn: (body: { profile: unknown; target_role: string; tone?: string }) =>
      apiFetch<JobEnvelope>("/v1/ai/resume/generate", { method: "POST", body }),
  });
}

export function useEnqueueLinkedIn() {
  return useMutation({
    mutationFn: (body: {
      headline: string;
      about: string;
      sections: Record<string, unknown>;
      target_role: string;
    }) => apiFetch<JobEnvelope>("/v1/ai/linkedin/optimize", { method: "POST", body }),
  });
}

export function useEnqueueInterview() {
  return useMutation({
    mutationFn: (body: {
      resume_id: string;
      target_role: string;
      company?: string;
      difficulty: "junior" | "mid" | "senior" | "staff";
      topics?: string[];
    }) => apiFetch<JobEnvelope>("/v1/ai/interview/generate", { method: "POST", body }),
  });
}

// ─── Billing ──────────────────────────────────────────────────────────
export function useCheckout() {
  return useMutation({
    mutationFn: (plan: "pro" | "premium") =>
      apiFetch<{ url: string }>("/v1/billing/checkout", { method: "POST", body: { plan } }),
    onSuccess: ({ url }) => {
      if (url) window.location.href = url;
    },
  });
}

// ─── Resume Intelligence ──────────────────────────────────────────────

/**
 * Waits for a queued job to finish and returns its output.
 *
 * Every AI endpoint is async, so each caller would otherwise write its own
 * poll loop. Centralizing it also centralizes the failure handling: a job that
 * dies must reject rather than poll forever, and an aborted request (the user
 * navigating away) must stop polling.
 */
export async function waitForJob<T>(
  jobId: string,
  opts: { signal?: AbortSignal; intervalMs?: number; timeoutMs?: number } = {},
): Promise<T> {
  const interval = opts.intervalMs ?? 1500;
  const timeout = opts.timeoutMs ?? 4 * 60 * 1000;
  const startedAt = Date.now();

  for (;;) {
    if (opts.signal?.aborted) throw new DOMException("Aborted", "AbortError");
    if (Date.now() - startedAt > timeout) {
      throw new Error("This is taking longer than expected. Check back in a moment.");
    }

    await new Promise((r) => setTimeout(r, interval));
    if (opts.signal?.aborted) throw new DOMException("Aborted", "AbortError");

    const res = await apiFetch<{ job: AIJob; output?: T }>(`/v1/jobs/${jobId}`);
    if (res.job.status === "completed") {
      if (res.output === undefined) throw new Error("The job finished but returned no result.");
      return res.output;
    }
    if (["failed", "dead"].includes(res.job.status)) {
      throw new Error(res.job.error || "The job failed. Please try again.");
    }
  }
}

/** Uploads a document and waits for the import to finish. */
export function useImportResume() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      file: File;
      title?: string;
      optimize?: boolean;
      targetRole?: string;
      signal?: AbortSignal;
    }) => {
      const form = new FormData();
      form.append("file", input.file);
      if (input.title) form.append("title", input.title);
      if (input.optimize) form.append("optimize", "true");
      if (input.targetRole) form.append("target_role", input.targetRole);

      const started = await apiUpload<ImportResponse>("/v1/resumes/import", form);
      const output = await waitForJob<ImportResult>(started.job_id, { signal: input.signal });
      return { ...output, resume_id: output.resume_id || started.resume_id, document: started.document };
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resumes"] }),
  });
}

/** Tailors a résumé to a job description and waits for the result. */
export function useTailorResume() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      resumeId?: string;
      resume?: ResumeContent;
      jobDescription: string;
      targetRole?: string;
      targetCompany?: string;
      save?: boolean;
      saveAs?: string;
      signal?: AbortSignal;
    }) => {
      const started = await apiFetch<JobEnvelope>("/v1/ai/resume/tailor", {
        method: "POST",
        body: {
          resume_id: input.resumeId,
          resume: input.resume,
          job_description: input.jobDescription,
          target_role: input.targetRole,
          target_company: input.targetCompany,
          save: input.save,
          save_as: input.saveAs,
        },
      });
      return waitForJob<TailorResult>(started.job_id, { signal: input.signal });
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resumes"] }),
  });
}

/**
 * Instant ATS analysis. Runs the deterministic analyzer server-side with no
 * provider call, so it is fast enough to refresh while the user edits.
 */
export function useQuickAnalysis(
  input: { resumeId?: string; resume?: ResumeContent; jobDescription?: string },
  enabled = true,
) {
  return useQuery({
    queryKey: ["analysis", "sync", input.resumeId, input.jobDescription, input.resume],
    queryFn: () =>
      apiFetch<ATSAnalysis>("/v1/ai/resume/analyze", {
        method: "POST",
        body: {
          resume_id: input.resumeId,
          resume: input.resume,
          job_description: input.jobDescription,
          sync: true,
        },
      }),
    enabled: enabled && (!!input.resumeId || !!input.resume),
    staleTime: 30_000,
  });
}

/** Full AI review: the model scores the résumé and writes the recommendations. */
export function useDeepAnalysis() {
  return useMutation({
    mutationFn: async (input: {
      resumeId?: string;
      resume?: ResumeContent;
      jobDescription?: string;
      targetRole?: string;
      signal?: AbortSignal;
    }) => {
      const started = await apiFetch<JobEnvelope>("/v1/ai/resume/analyze", {
        method: "POST",
        body: {
          resume_id: input.resumeId,
          resume: input.resume,
          job_description: input.jobDescription,
          target_role: input.targetRole,
        },
      });
      return waitForJob<ResumeAnalysis>(started.job_id, { signal: input.signal });
    },
  });
}

/** Downloads a résumé as PDF, DOCX, or plain text. */
export function useExportResume() {
  return useMutation({
    mutationFn: ({ id, format }: { id: string; format: ExportFormat }) =>
      apiDownload(`/v1/resumes/${id}/export?format=${format}`, `resume.${format}`),
  });
}

// ─── Typed helpers for engine outputs ─────────────────────────────────
export type ResumeOptimizeResult = ResumeOptimizationOutput;
export type LinkedInResult = LinkedInOptimizationOutput;
export type InterviewResult = InterviewOutput;
