"use client";
import * as React from "react";
import { motion } from "framer-motion";
import {
  AlertTriangle,
  CheckCircle2,
  Info,
  Lightbulb,
  Sparkles,
  TrendingUp,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Separator } from "@/components/ui/separator";
import { cn } from "@/lib/utils";
import type { ATSAnalysis, FormattingIssue, ResumeAnalysis } from "@/lib/api/types";

/** Score bands drive both colour and the plain-English label. */
function band(score: number) {
  if (score >= 85) return { tone: "success", label: "Excellent" } as const;
  if (score >= 70) return { tone: "primary", label: "Strong" } as const;
  if (score >= 50) return { tone: "warning", label: "Needs work" } as const;
  return { tone: "destructive", label: "Weak" } as const;
}

const TONE_TEXT = {
  success: "text-success",
  primary: "text-primary",
  warning: "text-warning",
  destructive: "text-destructive",
} as const;

const TONE_STROKE = {
  success: "stroke-success",
  primary: "stroke-primary",
  warning: "stroke-warning",
  destructive: "stroke-destructive",
} as const;

/** A circular score dial. Reads faster than a number alone. */
export function ScoreDial({
  score,
  size = 132,
  label,
}: {
  score: number;
  size?: number;
  label?: string;
}) {
  const v = Math.max(0, Math.min(100, Math.round(score)));
  const { tone, label: bandLabel } = band(v);
  const stroke = 9;
  const radius = (size - stroke) / 2;
  const circumference = 2 * Math.PI * radius;

  return (
    <div className="relative inline-flex flex-col items-center" style={{ width: size }}>
      <svg width={size} height={size} className="-rotate-90">
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          strokeWidth={stroke}
          className="fill-none stroke-secondary"
        />
        <motion.circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          strokeWidth={stroke}
          strokeLinecap="round"
          className={cn("fill-none", TONE_STROKE[tone])}
          initial={{ strokeDashoffset: circumference }}
          animate={{ strokeDashoffset: circumference - (v / 100) * circumference }}
          transition={{ duration: 0.9, ease: [0.4, 0, 0.2, 1] }}
          style={{ strokeDasharray: circumference }}
        />
      </svg>
      <div className="absolute inset-0 flex flex-col items-center justify-center">
        <span className={cn("font-mono text-3xl font-semibold tabular-nums", TONE_TEXT[tone])}>
          {v}
        </span>
        <span className="text-2xs text-muted-foreground">{label ?? bandLabel}</span>
      </div>
    </div>
  );
}

function BreakdownBar({ label, value }: { label: string; value: number }) {
  const v = Math.max(0, Math.min(100, value));
  const { tone } = band(v);
  return (
    <div>
      <div className="flex items-center justify-between text-xs">
        <span className="text-muted-foreground">{label}</span>
        <span className="font-mono tabular-nums">{v}</span>
      </div>
      <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-secondary">
        <motion.div
          initial={{ width: 0 }}
          animate={{ width: `${v}%` }}
          transition={{ duration: 0.7, ease: [0.4, 0, 0.2, 1] }}
          className={cn(
            "h-full rounded-full",
            tone === "success" && "bg-success",
            tone === "primary" && "bg-primary",
            tone === "warning" && "bg-warning",
            tone === "destructive" && "bg-destructive",
          )}
        />
      </div>
    </div>
  );
}

const SEVERITY_ICON = {
  high: <AlertTriangle className="h-3.5 w-3.5 text-destructive" />,
  medium: <AlertTriangle className="h-3.5 w-3.5 text-warning" />,
  low: <Info className="h-3.5 w-3.5 text-muted-foreground" />,
};

function IssueList({ issues }: { issues: FormattingIssue[] }) {
  if (issues.length === 0) {
    return (
      <p className="inline-flex items-center gap-1.5 text-sm text-success">
        <CheckCircle2 className="h-4 w-4" />
        No formatting problems detected.
      </p>
    );
  }
  // Most severe first: that is the order the user should fix them in.
  const order = { high: 0, medium: 1, low: 2 } as const;
  const sorted = [...issues].sort((a, b) => order[a.severity] - order[b.severity]);

  return (
    <ul className="space-y-2">
      {sorted.map((i, idx) => (
        <li key={`${i.code}-${idx}`} className="flex items-start gap-2 text-sm">
          <span className="mt-0.5 shrink-0">{SEVERITY_ICON[i.severity]}</span>
          <span className="text-foreground/90">{i.message}</span>
        </li>
      ))}
    </ul>
  );
}

function KeywordCloud({
  title,
  words,
  variant,
  emptyHint,
}: {
  title: string;
  words: string[];
  variant: "success" | "outline";
  emptyHint: string;
}) {
  return (
    <div>
      <p className="text-2xs font-medium uppercase tracking-wider text-muted-foreground">
        {title} {words.length > 0 && <span className="font-mono">({words.length})</span>}
      </p>
      <div className="mt-2 flex flex-wrap gap-1.5">
        {words.length === 0 ? (
          <p className="text-sm text-muted-foreground">{emptyHint}</p>
        ) : (
          words.map((w) => (
            <Badge key={w} variant={variant}>
              {w}
            </Badge>
          ))
        )}
      </div>
    </div>
  );
}

function isDeep(a: ATSAnalysis | ResumeAnalysis): a is ResumeAnalysis {
  return "scoredBy" in a;
}

/**
 * Renders an ATS report. Accepts either the instant deterministic analysis or
 * the full AI review — the extra sections simply appear when present.
 */
export function ATSReport({
  analysis,
  scoreBefore,
  className,
}: {
  analysis: ATSAnalysis | ResumeAnalysis;
  /** When set, shows the improvement tailoring achieved. */
  scoreBefore?: number;
  className?: string;
}) {
  const deep = isDeep(analysis) ? analysis : null;
  const delta = scoreBefore != null ? analysis.atsScore - scoreBefore : null;

  return (
    <div className={cn("space-y-5", className)}>
      <Card>
        <CardContent className="flex flex-col items-center gap-6 p-6 sm:flex-row sm:items-start">
          <div className="flex flex-col items-center gap-2">
            <ScoreDial score={analysis.atsScore} />
            {delta != null && delta !== 0 && (
              <span
                className={cn(
                  "inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-2xs font-medium",
                  delta > 0 ? "bg-success/10 text-success" : "bg-destructive/10 text-destructive",
                )}
              >
                <TrendingUp className={cn("h-3 w-3", delta < 0 && "rotate-180")} />
                {delta > 0 ? "+" : ""}
                {delta} from {scoreBefore}
              </span>
            )}
          </div>

          <div className="min-w-0 flex-1 space-y-4">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-[15px] font-semibold tracking-tight">ATS compatibility</h3>
                {deep && (
                  // Surfacing this matters: a "rules" badge means the AI was
                  // unavailable, so the number is mechanical rather than a
                  // holistic judgement.
                  <Badge variant={deep.scoredBy === "model" ? "primary" : "default"}>
                    {deep.scoredBy === "model" ? (
                      <>
                        <Sparkles className="h-3 w-3" /> AI scored
                      </>
                    ) : (
                      "Rule-based score"
                    )}
                  </Badge>
                )}
              </div>
              {deep?.scoreRationale && (
                <p className="mt-1.5 text-sm text-muted-foreground">{deep.scoreRationale}</p>
              )}
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <BreakdownBar label="Keyword match" value={analysis.breakdown.keywordMatch} />
              <BreakdownBar label="Completeness" value={analysis.breakdown.completeness} />
              <BreakdownBar label="Formatting" value={analysis.breakdown.formatting} />
              <BreakdownBar label="Content quality" value={analysis.breakdown.contentQuality} />
            </div>
          </div>
        </CardContent>
      </Card>

      {(analysis.matchedKeywords.length > 0 || analysis.missingKeywords.length > 0) && (
        <Card>
          <CardHeader>
            <CardTitle>Keywords</CardTitle>
            <CardDescription>
              Matched against the job description you supplied.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-5">
            <KeywordCloud
              title="Matched"
              words={analysis.matchedKeywords}
              variant="success"
              emptyHint="No overlap found yet."
            />
            <Separator />
            <KeywordCloud
              title="Missing"
              words={analysis.missingKeywords}
              variant="outline"
              emptyHint="Nothing important is missing."
            />
            {analysis.missingKeywords.length > 0 && (
              <p className="text-2xs text-muted-foreground">
                Only add these if your real experience supports them. Lumara will never
                invent a skill for you.
              </p>
            )}
          </CardContent>
        </Card>
      )}

      {deep && (deep.strengths.length > 0 || deep.improvements.length > 0) && (
        <div className="grid gap-4 lg:grid-cols-2">
          {deep.strengths.length > 0 && (
            <Card>
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <CheckCircle2 className="h-4 w-4 text-success" /> Strengths
                </CardTitle>
              </CardHeader>
              <CardContent>
                <ul className="space-y-2.5 text-sm leading-relaxed">
                  {deep.strengths.map((s, i) => (
                    <li key={i} className="flex items-start gap-2">
                      <span className="mt-2 inline-block h-1 w-1 shrink-0 rounded-full bg-success" />
                      {s}
                    </li>
                  ))}
                </ul>
              </CardContent>
            </Card>
          )}
          {deep.improvements.length > 0 && (
            <Card>
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <Lightbulb className="h-4 w-4 text-warning" /> Improvements
                </CardTitle>
              </CardHeader>
              <CardContent>
                <ul className="space-y-2.5 text-sm leading-relaxed">
                  {deep.improvements.map((s, i) => (
                    <li key={i} className="flex items-start gap-2">
                      <span className="mt-2 inline-block h-1 w-1 shrink-0 rounded-full bg-warning" />
                      {s}
                    </li>
                  ))}
                </ul>
              </CardContent>
            </Card>
          )}
        </div>
      )}

      {deep && (deep.skillsGap.length > 0 || deep.recommendedSkills.length > 0) && (
        <Card>
          <CardHeader>
            <CardTitle>Skills gap</CardTitle>
            <CardDescription>
              Worth learning for this role — not claims to add to your résumé.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {deep.skillsGap.length > 0 && (
              <KeywordCloud
                title="Not evidenced"
                words={deep.skillsGap}
                variant="outline"
                emptyHint=""
              />
            )}
            {deep.recommendedSkills.length > 0 && (
              <KeywordCloud
                title="Recommended"
                words={deep.recommendedSkills}
                variant="outline"
                emptyHint=""
              />
            )}
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle>Sections & formatting</CardTitle>
          <CardDescription>
            {analysis.sectionCompleteness.missing.length === 0
              ? "All standard sections are present."
              : `Missing: ${analysis.sectionCompleteness.missing.join(", ")}.`}
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex flex-wrap gap-1.5">
            {analysis.sectionCompleteness.present.map((s) => (
              <Badge key={s} variant="success">
                {s}
              </Badge>
            ))}
            {analysis.sectionCompleteness.missing.map((s) => (
              <Badge key={s} variant="destructive">
                {s}
              </Badge>
            ))}
          </div>
          <Separator />
          <IssueList issues={analysis.formattingIssues} />
        </CardContent>
      </Card>

      {deep?.overallRecommendation && (
        <Card className="border-primary/40 bg-primary/[0.03]">
          <CardContent className="flex items-start gap-3 p-5">
            <Sparkles className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
            <p className="text-sm leading-relaxed">{deep.overallRecommendation}</p>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
