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

// The canonical resume shape. Every legacy field name is unchanged; the
// additions below are all optional, so resumes saved by older builds still
// render correctly.
export interface ResumeContent {
  header?: ResumeHeader;
  summary?: string;
  experience?: ResumeExperience[];
  education?: ResumeEducation[];
  skills?: string[];
  skill_groups?: { category: string; skills: string[] }[];
  projects?: { name?: string; summary?: string; tech?: string[]; link?: string }[];
  certifications?: { name?: string; issuer?: string; issued?: string; expires?: string }[];
  awards?: { name?: string; issuer?: string; date?: string; detail?: string }[];
  publications?: { title?: string; publisher?: string; date?: string; link?: string }[];
  languages?: { name?: string; proficiency?: string }[];
  meta?: {
    source?: string;
    source_file?: string;
    pages?: number;
    ocr_used?: boolean;
    extracted_at?: string;
  };
}

export interface ResumeHeader {
  name?: string;
  email?: string;
  phone?: string;
  location?: string;
  linkedin?: string;
  github?: string;
  portfolio?: string;
  links?: string[];
}

export interface ResumeExperience {
  company?: string;
  role?: string;
  location?: string;
  start?: string;
  end?: string;
  bullets?: string[];
  responsibilities?: string[];
  achievements?: string[];
}

export interface ResumeEducation {
  school?: string;
  degree?: string;
  field?: string;
  location?: string;
  year?: string;
  start?: string;
  end?: string;
  gpa?: string;
  details?: string[];
}

// ─── Resume Intelligence ──────────────────────────────────────────────

export type ExportFormat = "pdf" | "docx" | "txt";

export interface ImportResponse extends JobEnvelope {
  resume_id: string;
  document: { pages: number; ocr_used: boolean; characters: number };
}

export type IssueSeverity = "high" | "medium" | "low";

export interface FormattingIssue {
  code: string;
  message: string;
  severity: IssueSeverity;
  section?: string;
}

export interface SectionCompleteness {
  present: string[];
  missing: string[];
  score: number;
}

export interface ScoreBreakdown {
  keywordMatch: number;
  completeness: number;
  formatting: number;
  contentQuality: number;
}

/** Deterministic analysis, returned directly by the `sync` analyze path. */
export interface ATSAnalysis {
  atsScore: number;
  matchedKeywords: string[];
  missingKeywords: string[];
  sectionCompleteness: SectionCompleteness;
  formattingIssues: FormattingIssue[];
  breakdown: ScoreBreakdown;
}

/** Full analysis: the model's score plus its qualitative review. */
export interface ResumeAnalysis extends ATSAnalysis {
  /** "model" normally; "rules" when the AI was unavailable. */
  scoredBy: "model" | "rules";
  scoreRationale?: string;
  recommendedSkills: string[];
  strengths: string[];
  improvements: string[];
  skillsGap: string[];
  overallRecommendation?: string;
}

export interface JobRequirements {
  title?: string;
  seniority_level?: string;
  required_skills?: string[];
  preferred_skills?: string[];
  responsibilities?: string[];
  technologies?: string[];
  industry_keywords?: string[];
}

export interface FabricationReport {
  added_companies?: string[];
  added_schools?: string[];
  added_certifications?: string[];
  added_dates?: string[];
}

export interface TailorResult {
  resume: ResumeContent;
  requirements?: JobRequirements;
  analysis: ResumeAnalysis;
  changes: { section: string; before: string; after: string; why: string }[];
  scoreBefore: number;
  scoreAfter: number;
  /** Present only when the model tried to invent facts and they were stripped. */
  fabrications?: FabricationReport;
  rendered?: string;
}

export interface ImportResult {
  resume: ResumeContent;
  warnings?: string[];
  resume_id?: string;
  rendered?: string;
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
