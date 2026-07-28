"use client";
import * as React from "react";
import { Sparkles, Wand2, Loader2, ArrowRight } from "lucide-react";
import { motion, AnimatePresence } from "framer-motion";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Badge } from "@/components/ui/badge";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import { Separator } from "@/components/ui/separator";
import { ScoreDial } from "./ats-report";
import { useDeepAnalysis, useQuickAnalysis } from "@/lib/api/hooks";
import type { ResumeAnalysis, ResumeOptimizationOutput } from "@/lib/api/types";

export type Improvement = ResumeOptimizationOutput["improvements"][number];

/**
 * Live ATS score for the résumé being edited.
 *
 * The instant read uses the server's synchronous analyzer — no provider call,
 * so it refreshes cheaply as the user edits. The deep review is opt-in because
 * it costs a model call and counts against quota.
 */
function LiveScore({
  resumeId,
  jobDescription,
}: {
  resumeId: string;
  jobDescription: string;
}) {
  const quick = useQuickAnalysis({
    resumeId,
    jobDescription: jobDescription.trim() || undefined,
  });
  const deepMutation = useDeepAnalysis();
  const [deep, setDeep] = React.useState<ResumeAnalysis | null>(null);

  async function runDeep() {
    try {
      const out = await deepMutation.mutateAsync({
        resumeId,
        jobDescription: jobDescription.trim() || undefined,
      });
      setDeep(out);
    } catch {
      /* the mutation surfaces its own error state below */
    }
  }

  const shown = deep ?? quick.data;

  if (quick.isLoading && !shown) {
    return (
      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <Loader2 className="h-4 w-4 animate-spin" /> Scoring…
      </div>
    );
  }
  if (!shown) {
    return (
      <p className="text-sm text-muted-foreground">
        Save some content to see your ATS score.
      </p>
    );
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-col items-center">
        <ScoreDial score={shown.atsScore} size={112} />
        <p className="mt-2 text-2xs text-muted-foreground">
          {deep ? "Full AI review" : "Instant estimate"}
          {!jobDescription.trim() && " · add a job description for a sharper score"}
        </p>
      </div>

      {deep?.scoreRationale && (
        <p className="rounded-lg border border-border bg-background p-3 text-xs leading-relaxed">
          {deep.scoreRationale}
        </p>
      )}

      <div className="space-y-2">
        {(
          [
            ["Keywords", shown.breakdown.keywordMatch],
            ["Completeness", shown.breakdown.completeness],
            ["Formatting", shown.breakdown.formatting],
            ["Content", shown.breakdown.contentQuality],
          ] as const
        ).map(([label, value]) => (
          <div key={label} className="flex items-center gap-2 text-xs">
            <span className="w-24 shrink-0 text-muted-foreground">{label}</span>
            <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-secondary">
              <div className="h-full rounded-full bg-primary" style={{ width: `${value}%` }} />
            </div>
            <span className="w-7 text-right font-mono tabular-nums">{value}</span>
          </div>
        ))}
      </div>

      {shown.formattingIssues.length > 0 && (
        <>
          <Separator />
          <div>
            <p className="text-2xs font-medium uppercase tracking-wider text-muted-foreground">
              Fix these
            </p>
            <ul className="mt-2 space-y-1.5 text-xs leading-relaxed">
              {shown.formattingIssues.slice(0, 5).map((i, idx) => (
                <li key={`${i.code}-${idx}`} className="text-foreground/90">
                  · {i.message}
                </li>
              ))}
            </ul>
          </div>
        </>
      )}

      {!deep && (
        <Button
          onClick={runDeep}
          loading={deepMutation.isPending}
          variant="outline"
          className="w-full"
        >
          {!deepMutation.isPending && <Sparkles />}
          {deepMutation.isPending ? "Reviewing…" : "Run full AI review"}
        </Button>
      )}
    </div>
  );
}

export function AICopilot({
  resumeId,
  targetRole,
  setTargetRole,
  targetCompany,
  setTargetCompany,
  jobDescription,
  setJobDescription,
  onOptimize,
  loading,
  improvements,
  missingKeywords,
}: {
  resumeId: string;
  targetRole: string;
  setTargetRole: (v: string) => void;
  targetCompany: string;
  setTargetCompany: (v: string) => void;
  jobDescription: string;
  setJobDescription: (v: string) => void;
  onOptimize: () => void;
  loading: boolean;
  improvements: Improvement[];
  missingKeywords: string[];
}) {
  return (
    <aside className="flex h-full flex-col overflow-y-auto border-l border-border bg-card/40">
      <div className="border-b border-border p-5">
        <div className="flex items-center gap-2">
          <div className="inline-flex h-7 w-7 items-center justify-center rounded-md bg-primary/10 text-primary ring-1 ring-primary/20">
            <Sparkles className="h-3.5 w-3.5" />
          </div>
          <h2 className="text-[15px] font-semibold tracking-tight">AI Copilot</h2>
        </div>
        <p className="mt-1.5 text-xs text-muted-foreground">
          Tell Lumara who you're targeting. It rewrites with your real experience.
        </p>
      </div>

      <Tabs defaultValue="target" className="flex flex-1 flex-col">
        <div className="border-b border-border px-5 pt-3">
          <TabsList className="grid w-full grid-cols-3">
            <TabsTrigger value="target">Target</TabsTrigger>
            <TabsTrigger value="score">Score</TabsTrigger>
            <TabsTrigger value="suggestions">
              Ideas
              {improvements.length > 0 && (
                <Badge variant="primary" className="ml-2">
                  {improvements.length}
                </Badge>
              )}
            </TabsTrigger>
          </TabsList>
        </div>

        <TabsContent value="score" className="flex-1 overflow-y-auto px-5 py-5">
          <LiveScore resumeId={resumeId} jobDescription={jobDescription} />
        </TabsContent>

        <TabsContent value="target" className="flex-1 px-5 py-5">
          <div className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="target_role">Target role</Label>
              <Input
                id="target_role"
                placeholder="Senior Backend Engineer"
                value={targetRole}
                onChange={(e) => setTargetRole(e.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="target_company">Target company (optional)</Label>
              <Input
                id="target_company"
                placeholder="Stripe"
                value={targetCompany}
                onChange={(e) => setTargetCompany(e.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="jd">Job description (optional)</Label>
              <Textarea
                id="jd"
                placeholder="Paste the JD for sharper targeting…"
                value={jobDescription}
                onChange={(e) => setJobDescription(e.target.value)}
                rows={8}
              />
            </div>
            <Button
              onClick={onOptimize}
              loading={loading}
              disabled={!targetRole.trim()}
              className="w-full"
              size="lg"
            >
              {!loading && <Wand2 />}
              {loading ? "Optimizing…" : "Optimize for ATS"}
            </Button>
            <p className="text-2xs text-muted-foreground">
              Optimization runs as a background job. You can keep editing while it works.
            </p>
          </div>
        </TabsContent>

        <TabsContent value="suggestions" className="flex-1 px-5 py-5">
          {improvements.length === 0 && !loading && (
            <p className="text-sm text-muted-foreground">
              Run an optimization to see line-by-line suggestions here.
            </p>
          )}
          {loading && (
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" /> Working…
            </div>
          )}
          {missingKeywords.length > 0 && (
            <div className="mb-5">
              <p className="mb-2 text-2xs font-medium uppercase tracking-wider text-muted-foreground">
                Missing keywords
              </p>
              <div className="flex flex-wrap gap-1.5">
                {missingKeywords.map((k) => (
                  <Badge key={k} variant="outline">{k}</Badge>
                ))}
              </div>
            </div>
          )}
          <AnimatePresence>
            <ul className="space-y-3">
              {improvements.map((s, i) => (
                <motion.li
                  key={`${s.section}-${i}`}
                  initial={{ opacity: 0, y: 6 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ delay: i * 0.04 }}
                  className="rounded-lg border border-border bg-background p-3.5"
                >
                  <p className="text-2xs font-medium uppercase tracking-wider text-primary">
                    {s.section}
                  </p>
                  <div className="mt-2 space-y-2">
                    <p className="text-xs text-muted-foreground line-through">{s.before}</p>
                    <div className="flex items-start gap-2">
                      <ArrowRight className="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary" />
                      <p className="text-sm">{s.after}</p>
                    </div>
                  </div>
                  <p className="mt-2 text-2xs italic text-muted-foreground">{s.why}</p>
                </motion.li>
              ))}
            </ul>
          </AnimatePresence>
        </TabsContent>
      </Tabs>
    </aside>
  );
}
