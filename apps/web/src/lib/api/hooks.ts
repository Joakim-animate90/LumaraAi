"use client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "./client";
import type {
  AIJob,
  InterviewOutput,
  JobEnvelope,
  LinkedAccount,
  LinkedInOptimizationOutput,
  Resume,
  ResumeContent,
  ResumeOptimizationOutput,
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

// ─── Typed helpers for engine outputs ─────────────────────────────────
export type ResumeOptimizeResult = ResumeOptimizationOutput;
export type LinkedInResult = LinkedInOptimizationOutput;
export type InterviewResult = InterviewOutput;
