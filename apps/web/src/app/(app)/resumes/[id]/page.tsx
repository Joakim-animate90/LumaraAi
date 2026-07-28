"use client";
import * as React from "react";
import { useParams, useRouter } from "next/navigation";
import { ChevronLeft, Check, Loader2, Plus, X, Sparkles } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Skeleton } from "@/components/ui/skeleton";
import { Badge } from "@/components/ui/badge";
import { AICopilot, type Improvement } from "@/components/app/ai-copilot";
import { DownloadMenu } from "@/components/app/download-menu";
import {
  useEnqueueResumeOptimize,
  useResume,
  useUpdateResume,
} from "@/lib/api/hooks";
import type { ResumeContent, ResumeExperience, ResumeOptimizationOutput } from "@/lib/api/types";
import { apiFetch } from "@/lib/api/client";

export default function ResumeEditorPage() {
  const params = useParams<{ id: string }>();
  const router = useRouter();
  const id = params.id;
  const { data: resume, isLoading } = useResume(id);
  const update = useUpdateResume(id);
  const optimize = useEnqueueResumeOptimize();

  const [title, setTitle] = React.useState("");
  const [draft, setDraft] = React.useState<ResumeContent>({});
  const [atsScore, setAtsScore] = React.useState<number | null>(null);
  const [dirty, setDirty] = React.useState(false);
  const [saving, setSaving] = React.useState(false);

  const [targetRole, setTargetRole] = React.useState("");
  const [targetCompany, setTargetCompany] = React.useState("");
  const [jobDescription, setJobDescription] = React.useState("");
  const [improvements, setImprovements] = React.useState<Improvement[]>([]);
  const [missingKeywords, setMissingKeywords] = React.useState<string[]>([]);
  const [optimizing, setOptimizing] = React.useState(false);

  // Hydrate
  React.useEffect(() => {
    if (resume) {
      setTitle(resume.title);
      setDraft(resume.content ?? {});
      setAtsScore(resume.ats_score);
    }
  }, [resume]);

  // Autosave with debounce.
  React.useEffect(() => {
    if (!dirty || !id) return;
    const t = setTimeout(async () => {
      setSaving(true);
      try {
        await update.mutateAsync({
          title: title.trim() || undefined,
          content: draft,
          ats_score: atsScore ?? undefined,
        });
      } finally {
        setSaving(false);
        setDirty(false);
      }
    }, 900);
    return () => clearTimeout(t);
  }, [dirty, draft, title, atsScore, id]);

  function patch<K extends keyof ResumeContent>(key: K, value: ResumeContent[K]) {
    setDraft((d) => ({ ...d, [key]: value }));
    setDirty(true);
  }

  async function runOptimize() {
    if (!id || !targetRole.trim()) return;
    setOptimizing(true);
    setImprovements([]);
    setMissingKeywords([]);
    try {
      const { job_id } = await optimize.mutateAsync({
        resume_id: id,
        target_role: targetRole.trim(),
        target_company: targetCompany.trim() || undefined,
        job_description: jobDescription.trim() || undefined,
      });
      // Poll
      for (;;) {
        await new Promise((r) => setTimeout(r, 1500));
        const res = await apiFetch<{ job: { status: string }; output?: ResumeOptimizationOutput }>(
          `/v1/jobs/${job_id}`,
        );
        if (res.job.status === "completed" && res.output) {
          setDraft(res.output.optimized_resume);
          setAtsScore(res.output.ats_score);
          setImprovements(res.output.improvements ?? []);
          setMissingKeywords(res.output.missing_keywords ?? []);
          setDirty(true);
          toast.success("Resume optimized");
          break;
        }
        if (["failed", "dead"].includes(res.job.status)) {
          toast.error("Optimization failed. Try again.");
          break;
        }
      }
    } catch (e: any) {
      toast.error(e.message ?? "Could not start optimization");
    } finally {
      setOptimizing(false);
    }
  }

  if (isLoading || !resume) {
    return (
      <div className="flex h-[calc(100vh-3.5rem)] items-center justify-center">
        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
      </div>
    );
  }

  return (
    <div className="flex h-[calc(100vh-3.5rem)] flex-col">
      <EditorTopbar
        resumeId={id}
        title={title}
        onTitleChange={(v) => {
          setTitle(v);
          setDirty(true);
        }}
        atsScore={atsScore}
        saving={saving}
        onBack={() => router.push("/resumes")}
      />

      <div className="grid min-h-0 flex-1 lg:grid-cols-[1fr_400px]">
        <div className="overflow-y-auto bg-background">
          <div className="mx-auto w-full max-w-3xl px-4 py-8 lg:px-10 lg:py-10">
            <article className="space-y-10 rounded-xl border border-border bg-card p-8 shadow-elev-1 md:p-12">
              <HeaderSection draft={draft} patch={patch} />
              <SummarySection draft={draft} patch={patch} />
              <ExperienceSection draft={draft} patch={patch} />
              <SkillsSection draft={draft} patch={patch} />
            </article>
          </div>
        </div>

        <div className="hidden h-full overflow-hidden lg:block">
          <AICopilot
            resumeId={id}
            targetRole={targetRole}
            setTargetRole={setTargetRole}
            targetCompany={targetCompany}
            setTargetCompany={setTargetCompany}
            jobDescription={jobDescription}
            setJobDescription={setJobDescription}
            onOptimize={runOptimize}
            loading={optimizing}
            improvements={improvements}
            missingKeywords={missingKeywords}
          />
        </div>
      </div>
    </div>
  );
}

function EditorTopbar({
  resumeId,
  title,
  onTitleChange,
  atsScore,
  saving,
  onBack,
}: {
  resumeId: string;
  title: string;
  onTitleChange: (v: string) => void;
  atsScore: number | null;
  saving: boolean;
  onBack: () => void;
}) {
  return (
    <div className="flex h-14 items-center justify-between gap-3 border-b border-border bg-background px-4 lg:px-6">
      <div className="flex min-w-0 items-center gap-2">
        <Button variant="ghost" size="icon" onClick={onBack} aria-label="Back">
          <ChevronLeft className="h-4 w-4" />
        </Button>
        <input
          value={title}
          onChange={(e) => onTitleChange(e.target.value)}
          aria-label="Resume title"
          className="min-w-0 max-w-md truncate rounded-md border border-transparent bg-transparent px-2 py-1 text-sm font-medium outline-none focus:border-border focus:bg-card"
        />
      </div>
      <div className="flex shrink-0 items-center gap-3">
        {atsScore != null && (
          <div className="hidden items-center gap-2 rounded-md border border-border bg-card px-2.5 py-1 text-xs sm:flex">
            <span className="text-muted-foreground">ATS</span>
            <span className="font-mono font-semibold">{Math.round(atsScore)}</span>
          </div>
        )}
        <span className="hidden items-center gap-1.5 text-2xs text-muted-foreground sm:inline-flex">
          {saving ? (
            <>
              <Loader2 className="h-3 w-3 animate-spin" /> Saving
            </>
          ) : (
            <>
              <Check className="h-3 w-3 text-success" /> Saved
            </>
          )}
        </span>
        <DownloadMenu resumeId={resumeId} size="sm" />
      </div>
    </div>
  );
}

function SectionTitle({ children }: { children: React.ReactNode }) {
  return (
    <h2 className="text-2xs font-medium uppercase tracking-wider text-muted-foreground">
      {children}
    </h2>
  );
}

function HeaderSection({
  draft,
  patch,
}: {
  draft: ResumeContent;
  patch: <K extends keyof ResumeContent>(k: K, v: ResumeContent[K]) => void;
}) {
  return (
    <section>
      <Input
        value={draft.header?.name ?? ""}
        onChange={(e) => patch("header", { ...draft.header, name: e.target.value })}
        placeholder="Your full name"
        className="h-auto border-none bg-transparent px-0 py-1 text-2xl font-semibold tracking-tight shadow-none focus-visible:border-none focus-visible:ring-0"
      />
      <div className="mt-2 grid grid-cols-1 gap-2 md:grid-cols-3">
        <FieldInline
          placeholder="email@domain.com"
          value={draft.header?.email ?? ""}
          onChange={(v) => patch("header", { ...draft.header, email: v })}
        />
        <FieldInline
          placeholder="+1 555 0000"
          value={draft.header?.phone ?? ""}
          onChange={(v) => patch("header", { ...draft.header, phone: v })}
        />
        <FieldInline
          placeholder="City, Country"
          value={draft.header?.location ?? ""}
          onChange={(v) => patch("header", { ...draft.header, location: v })}
        />
      </div>
    </section>
  );
}

function FieldInline({
  value,
  onChange,
  placeholder,
}: {
  value: string;
  onChange: (v: string) => void;
  placeholder: string;
}) {
  return (
    <Input
      value={value}
      onChange={(e) => onChange(e.target.value)}
      placeholder={placeholder}
      className="h-auto border-none bg-transparent px-0 py-1 text-sm text-muted-foreground shadow-none focus-visible:border-none focus-visible:ring-0"
    />
  );
}

function SummarySection({
  draft,
  patch,
}: {
  draft: ResumeContent;
  patch: <K extends keyof ResumeContent>(k: K, v: ResumeContent[K]) => void;
}) {
  return (
    <section>
      <SectionTitle>Summary</SectionTitle>
      <Textarea
        autoGrow
        value={draft.summary ?? ""}
        onChange={(e) => patch("summary", e.target.value)}
        placeholder="Two crisp lines on who you are and what you do best."
        className="mt-2 border-none bg-transparent px-0 py-1 text-[15px] leading-relaxed shadow-none focus-visible:border-none focus-visible:ring-0"
      />
    </section>
  );
}

function ExperienceSection({
  draft,
  patch,
}: {
  draft: ResumeContent;
  patch: <K extends keyof ResumeContent>(k: K, v: ResumeContent[K]) => void;
}) {
  const experience = draft.experience ?? [];

  const setExperience = (next: ResumeExperience[]) => patch("experience", next);

  return (
    <section>
      <div className="flex items-center justify-between">
        <SectionTitle>Experience</SectionTitle>
        <Button
          variant="ghost"
          size="sm"
          onClick={() =>
            setExperience([
              ...experience,
              { company: "", role: "", start: "", end: "", bullets: [""] },
            ])
          }
        >
          <Plus /> Add
        </Button>
      </div>
      <div className="mt-3 space-y-5">
        {experience.length === 0 && (
          <p className="text-sm text-muted-foreground">No experience yet — add your first role.</p>
        )}
        {experience.map((e, i) => (
          <div key={i} className="rounded-lg border border-border p-4 transition-colors hover:border-border">
            <div className="grid gap-2 sm:grid-cols-2">
              <FieldInline
                placeholder="Company"
                value={e.company ?? ""}
                onChange={(v) => {
                  const next = [...experience];
                  next[i] = { ...e, company: v };
                  setExperience(next);
                }}
              />
              <FieldInline
                placeholder="Role"
                value={e.role ?? ""}
                onChange={(v) => {
                  const next = [...experience];
                  next[i] = { ...e, role: v };
                  setExperience(next);
                }}
              />
            </div>
            <ul className="mt-3 space-y-2">
              {(e.bullets ?? []).map((b, j) => (
                <li key={j} className="flex items-start gap-2">
                  <span className="mt-2 inline-block h-1 w-1 shrink-0 rounded-full bg-muted-foreground" />
                  <Textarea
                    autoGrow
                    rows={1}
                    value={b}
                    placeholder="Action verb + metric + impact"
                    onChange={(ev) => {
                      const bullets = [...(e.bullets ?? [])];
                      bullets[j] = ev.target.value;
                      const next = [...experience];
                      next[i] = { ...e, bullets };
                      setExperience(next);
                    }}
                    className="min-h-[28px] border-none bg-transparent px-0 py-1 text-sm leading-6 shadow-none focus-visible:border-none focus-visible:ring-0"
                  />
                </li>
              ))}
            </ul>
            <div className="mt-2 flex items-center justify-between">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  const next = [...experience];
                  next[i] = { ...e, bullets: [...(e.bullets ?? []), ""] };
                  setExperience(next);
                }}
              >
                <Plus /> Bullet
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setExperience(experience.filter((_, k) => k !== i))}
                className="text-muted-foreground hover:text-destructive"
              >
                <X />
                Remove
              </Button>
            </div>
          </div>
        ))}
      </div>
    </section>
  );
}

function SkillsSection({
  draft,
  patch,
}: {
  draft: ResumeContent;
  patch: <K extends keyof ResumeContent>(k: K, v: ResumeContent[K]) => void;
}) {
  const skills = draft.skills ?? [];
  return (
    <section>
      <SectionTitle>Skills</SectionTitle>
      <div className="mt-2 flex flex-wrap items-center gap-1.5">
        {skills.map((s, i) => (
          <span
            key={i}
            className="group inline-flex items-center gap-1 rounded-md border border-border bg-secondary px-2 py-1 text-xs"
          >
            {s}
            <button
              type="button"
              onClick={() => patch("skills", skills.filter((_, j) => j !== i))}
              className="text-muted-foreground hover:text-foreground"
              aria-label="Remove"
            >
              <X className="h-3 w-3" />
            </button>
          </span>
        ))}
        <input
          placeholder={skills.length === 0 ? "Add skill, press Enter…" : "Add…"}
          onKeyDown={(e) => {
            if (e.key === "Enter" && e.currentTarget.value.trim()) {
              e.preventDefault();
              patch("skills", [...skills, e.currentTarget.value.trim()]);
              e.currentTarget.value = "";
            }
          }}
          className="flex-1 min-w-[120px] border-none bg-transparent px-1 py-1 text-xs outline-none placeholder:text-muted-foreground"
        />
      </div>
    </section>
  );
}
