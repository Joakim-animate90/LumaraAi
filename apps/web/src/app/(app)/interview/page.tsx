"use client";
import * as React from "react";
import { motion, AnimatePresence } from "framer-motion";
import { ChevronDown, Loader2, MessagesSquare, Wand2 } from "lucide-react";
import { toast } from "sonner";
import { PageHeader, PageShell } from "@/components/app/page-header";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { EmptyState } from "@/components/ui/empty";
import { useEnqueueInterview, useResumes } from "@/lib/api/hooks";
import { apiFetch } from "@/lib/api/client";
import type { InterviewOutput, InterviewQA } from "@/lib/api/types";
import { cn } from "@/lib/utils";

const CATEGORY_TONE: Record<string, "default" | "primary" | "success" | "warning"> = {
  behavioral: "primary",
  technical: "success",
  system_design: "warning",
  culture: "default",
};

export default function InterviewPage() {
  const { data: resumes } = useResumes();
  const [resumeId, setResumeId] = React.useState<string>("");
  const [targetRole, setTargetRole] = React.useState("");
  const [company, setCompany] = React.useState("");
  const [difficulty, setDifficulty] = React.useState<"junior" | "mid" | "senior" | "staff">("mid");
  const [working, setWorking] = React.useState(false);
  const [out, setOut] = React.useState<InterviewOutput | null>(null);
  const mutate = useEnqueueInterview();

  React.useEffect(() => {
    if (!resumeId && resumes?.[0]) setResumeId(resumes[0].id);
  }, [resumes, resumeId]);

  async function run() {
    if (!resumeId || !targetRole.trim()) return;
    setWorking(true);
    setOut(null);
    try {
      const { job_id } = await mutate.mutateAsync({
        resume_id: resumeId,
        target_role: targetRole,
        company: company || undefined,
        difficulty,
      });
      for (;;) {
        await new Promise((r) => setTimeout(r, 1500));
        const res = await apiFetch<{ job: { status: string }; output?: InterviewOutput }>(
          `/v1/jobs/${job_id}`,
        );
        if (res.job.status === "completed" && res.output) {
          setOut(res.output);
          toast.success("Interview set ready");
          break;
        }
        if (["failed", "dead"].includes(res.job.status)) {
          toast.error("Failed. Try again.");
          break;
        }
      }
    } finally {
      setWorking(false);
    }
  }

  return (
    <PageShell>
      <PageHeader
        title="Interview prep"
        description="STAR-format answers grounded in your real experience."
      />

      <Card className="mt-7">
        <CardHeader>
          <CardTitle>Generate a question set</CardTitle>
          <CardDescription>Eight high-signal questions, tuned to the role.</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
            <div className="space-y-1.5">
              <Label>Resume</Label>
              <Select value={resumeId} onValueChange={setResumeId}>
                <SelectTrigger>
                  <SelectValue placeholder="Select a resume" />
                </SelectTrigger>
                <SelectContent>
                  {resumes?.map((r) => (
                    <SelectItem key={r.id} value={r.id}>
                      {r.title}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label>Target role</Label>
              <Input
                value={targetRole}
                onChange={(e) => setTargetRole(e.target.value)}
                placeholder="Staff Engineer"
              />
            </div>
            <div className="space-y-1.5">
              <Label>Company (optional)</Label>
              <Input
                value={company}
                onChange={(e) => setCompany(e.target.value)}
                placeholder="Datadog"
              />
            </div>
            <div className="space-y-1.5">
              <Label>Difficulty</Label>
              <Select value={difficulty} onValueChange={(v) => setDifficulty(v as any)}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="junior">Junior</SelectItem>
                  <SelectItem value="mid">Mid</SelectItem>
                  <SelectItem value="senior">Senior</SelectItem>
                  <SelectItem value="staff">Staff+</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>
          <div className="mt-5 flex flex-wrap items-center gap-3">
            <Button
              onClick={run}
              loading={working}
              disabled={!resumeId || !targetRole.trim()}
              size="lg"
            >
              {!working && <Wand2 />}
              {working ? "Generating…" : "Generate questions"}
            </Button>
            {working && (
              <p className="text-2xs text-muted-foreground">
                This usually takes 8–15 seconds.
              </p>
            )}
          </div>
        </CardContent>
      </Card>

      <div className="mt-8 space-y-4">
        {!out && !working && (
          <EmptyState
            icon={<MessagesSquare className="h-5 w-5" />}
            title="No question set yet"
            description="Generate one above and a categorized list will appear here."
          />
        )}
        {working && (
          <div className="rounded-lg border border-dashed border-border bg-card/40 p-10 text-center">
            <Loader2 className="mx-auto h-5 w-5 animate-spin text-muted-foreground" />
            <p className="mt-3 text-sm text-muted-foreground">Drafting eight questions and STAR answers…</p>
          </div>
        )}
        {out?.questions.map((q, i) => (
          <QuestionCard key={i} q={q} index={i} />
        ))}
        {out?.tips_for_user && out.tips_for_user.length > 0 && (
          <Card>
            <CardHeader>
              <CardTitle>Coaching tips</CardTitle>
              <CardDescription>What to focus on between now and the loop.</CardDescription>
            </CardHeader>
            <CardContent>
              <ul className="space-y-2.5 text-sm leading-relaxed">
                {out.tips_for_user.map((t, i) => (
                  <li key={i} className="flex items-start gap-2">
                    <span className="mt-2 inline-block h-1 w-1 shrink-0 rounded-full bg-primary" />
                    {t}
                  </li>
                ))}
              </ul>
            </CardContent>
          </Card>
        )}
      </div>
    </PageShell>
  );
}

function QuestionCard({ q, index }: { q: InterviewQA; index: number }) {
  const [open, setOpen] = React.useState(index === 0);
  return (
    <motion.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ delay: index * 0.04 }}
    >
      <Card>
        <button
          onClick={() => setOpen((o) => !o)}
          className="flex w-full items-start justify-between gap-3 px-6 py-5 text-left"
        >
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <Badge variant={CATEGORY_TONE[q.category] ?? "default"} className="capitalize">
                {q.category.replace("_", " ")}
              </Badge>
            </div>
            <p className="mt-3 text-[15px] font-semibold leading-snug tracking-tight">
              {q.question}
            </p>
          </div>
          <ChevronDown
            className={cn(
              "mt-1 h-4 w-4 shrink-0 text-muted-foreground transition-transform",
              open && "rotate-180",
            )}
          />
        </button>
        <AnimatePresence initial={false}>
          {open && (
            <motion.div
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: "auto", opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={{ duration: 0.2, ease: "easeOut" }}
              className="overflow-hidden"
            >
              <div className="grid gap-3 px-6 pb-6 sm:grid-cols-2">
                <StarBlock tag="Situation" body={q.star_answer.situation} />
                <StarBlock tag="Task" body={q.star_answer.task} />
                <StarBlock tag="Action" body={q.star_answer.action} />
                <StarBlock tag="Result" body={q.star_answer.result} />
              </div>
              {q.follow_ups && q.follow_ups.length > 0 && (
                <div className="border-t border-border bg-secondary/40 px-6 py-4">
                  <p className="text-2xs font-medium uppercase tracking-wider text-muted-foreground">
                    Likely follow-ups
                  </p>
                  <ul className="mt-2 space-y-1 text-sm">
                    {q.follow_ups.map((f, i) => (
                      <li key={i}>· {f}</li>
                    ))}
                  </ul>
                </div>
              )}
            </motion.div>
          )}
        </AnimatePresence>
      </Card>
    </motion.div>
  );
}

function StarBlock({ tag, body }: { tag: string; body: string }) {
  return (
    <div className="rounded-md border border-border bg-background p-3.5">
      <p className="text-2xs font-medium uppercase tracking-wider text-primary">{tag}</p>
      <p className="mt-1.5 text-sm leading-relaxed">{body}</p>
    </div>
  );
}
