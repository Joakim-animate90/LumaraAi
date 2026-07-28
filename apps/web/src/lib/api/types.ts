export type Plan = "free" | "pro" | "premium";

export interface User {
  id: string;
  email: string;
  display_name: string;
  avatar_url: string;
  role: "user" | "admin";
  plan: Plan;
  created_at: string;
}

export type OAuthProvider = "google" | "github" | "linkedin";

export interface LinkedAccount {
  provider: OAuthProvider;
  provider_sub: string;
  email: string;
  scope: string;
  expires_at?: string;
}

export interface Resume {
  id: string;
  user_id: string;
  title: string;
  content: ResumeContent;
  target_role?: string;
  target_company?: string;
  ats_score: number | null;
  created_at: string;
  updated_at: string;
}

export interface ResumeContent {
  header?: { name?: string; email?: string; phone?: string; location?: string; links?: string[] };
  summary?: string;
  experience?: ResumeExperience[];
  education?: { school?: string; degree?: string; year?: string }[];
  skills?: string[];
  projects?: { name?: string; summary?: string; tech?: string[] }[];
}

export interface ResumeExperience {
  company?: string;
  role?: string;
  start?: string;
  end?: string;
  bullets?: string[];
}

export type JobStatus = "queued" | "processing" | "completed" | "failed" | "retrying" | "dead";

export type JobType =
  | "resume_generation"
  | "resume_optimization"
  | "linkedin_optimization"
  | "interview_generation"
  | "career_report";

export interface AIJob {
  id: string;
  user_id: string;
  type: JobType;
  status: JobStatus;
  provider?: string;
  model?: string;
  attempt: number;
  max_attempts: number;
  error?: string;
  queued_at: string;
  started_at?: string;
  completed_at?: string;
}

export interface JobEnvelope {
  job_id: string;
  status: JobStatus;
  poll: string;
  replayed?: boolean;
}

export interface ResumeOptimizationOutput {
  optimized_resume: ResumeContent;
  ats_score: number;
  improvements: {
    section: string;
    before: string;
    after: string;
    why: string;
  }[];
  missing_keywords: string[];
}

export interface LinkedInOptimizationOutput {
  headline: string;
  about: string;
  sections: Record<string, unknown>;
  score: number;
  suggestions: string[];
  keywords_added: string[];
}

export interface InterviewQA {
  question: string;
  category: "behavioral" | "technical" | "system_design" | "culture";
  star_answer: {
    situation: string;
    task: string;
    action: string;
    result: string;
  };
  follow_ups?: string[];
}

export interface InterviewOutput {
  questions: InterviewQA[];
  tips_for_user: string[];
}
