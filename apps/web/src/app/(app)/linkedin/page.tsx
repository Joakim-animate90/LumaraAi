"use client";
import * as React from "react";
import { Wand2, Loader2, Linkedin, Search, Eye } from "lucide-react";
import { toast } from "sonner";
import { motion } from "framer-motion";
import { PageHeader, PageShell } from "@/components/app/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Badge } from "@/components/ui/badge";
import { ScoreCard } from "@/components/app/score-card";
import { useEnqueueLinkedIn } from "@/lib/api/hooks";
import { apiFetch } from "@/lib/api/client";
import type { LinkedInOptimizationOutput } from "@/lib/api/types";

export default function LinkedInPage() {
  const [headline, setHeadline] = React.useState("");
  const [about, setAbout] = React.useState("");
  const [targetRole, setTargetRole] = React.useState("");
  const [working, setWorking] = React.useState(false);
  const [out, setOut] = React.useState<LinkedInOptimizationOutput | null>(null);
  const mutate = useEnqueueLinkedIn();

  async function run() {
    if (!headline.trim() || !targetRole.trim()) return;
    setWorking(true);
    setOut(null);
    try {
      const { job_id } = await mutate.mutateAsync({
        headline,
        about,
        sections: {},
        target_role: targetRole,
      });
      for (;;) {
        await new Promise((r) => setTimeout(r, 1500));
        const res = await apiFetch<{ job: { status: string }; output?: LinkedInOptimizationOutput }>(
          `/v1/jobs/${job_id}`,
        );
        if (res.job.status === "completed" && res.output) {
          setOut(res.output);
          toast.success("LinkedIn rewritten");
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
        title="LinkedIn optimizer"
        description="Recruiter-search-friendly headline and About, written in your voice."
      />

      <div className="mt-7 grid gap-5 lg:grid-cols-[1fr_1.1fr]">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Linkedin className="h-4 w-4 text-[#0A66C2]" /> Your current profile
            </CardTitle>
            <CardDescription>Paste what you have today.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="headline">Headline</Label>
              <Input
                id="headline"
                value={headline}
                onChange={(e) => setHeadline(e.target.value)}
                placeholder="e.g. Software Engineer @ Stripe"
                maxLength={220}
              />
              <p className="text-2xs text-muted-foreground">{headline.length}/220</p>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="about">About</Label>
              <Textarea
                id="about"
                value={about}
                onChange={(e) => setAbout(e.target.value)}
                rows={10}
                placeholder="Your current About section…"
                maxLength={2600}
              />
              <p className="text-2xs text-muted-foreground">{about.length}/2,600</p>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="role">Target role</Label>
              <Input
                id="role"
                value={targetRole}
                onChange={(e) => setTargetRole(e.target.value)}
                placeholder="Senior Product Manager"
              />
            </div>
            <Button
              onClick={run}
              loading={working}
              disabled={!headline.trim() || !targetRole.trim()}
              size="lg"
              className="w-full"
            >
              {!working && <Wand2 />}
              {working ? "Rewriting…" : "Rewrite for recruiters"}
            </Button>
          </CardContent>
        </Card>

        <div className="space-y-5">
          {out && (
            <div className="grid gap-4 sm:grid-cols-2">
              <ScoreCard label="Profile score" value={Math.round(out.score)} hint="Recruiter search-readiness" />
              <Card className="p-5">
                <div className="flex items-center gap-2">
                  <Search className="h-4 w-4 text-muted-foreground" />
                  <span className="text-sm text-muted-foreground">Keywords added</span>
                </div>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {(out.keywords_added ?? []).slice(0, 12).map((k) => (
                    <Badge key={k} variant="primary">{k}</Badge>
                  ))}
                  {(out.keywords_added ?? []).length === 0 && (
                    <p className="text-2xs text-muted-foreground">No additions needed.</p>
                  )}
                </div>
              </Card>
            </div>
          )}

          <motion.div
            key={out?.headline ?? "idle"}
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
          >
            <Card>
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <Eye className="h-4 w-4" /> Optimized preview
                </CardTitle>
                <CardDescription>How your profile reads after Lumara's rewrite.</CardDescription>
              </CardHeader>
              <CardContent>
                {!out && !working && (
                  <div className="flex flex-col items-center justify-center rounded-lg border border-dashed border-border bg-background p-10 text-center">
                    <p className="text-sm font-medium">Nothing here yet.</p>
                    <p className="mt-1 text-sm text-muted-foreground">
                      Fill in your current profile and click Rewrite.
                    </p>
                  </div>
                )}
                {working && (
                  <div className="flex items-center gap-2 text-sm text-muted-foreground">
                    <Loader2 className="h-4 w-4 animate-spin" /> Working… polishing your About section.
                  </div>
                )}
                {out && (
                  <div className="space-y-5">
                    <div>
                      <p className="text-2xs font-medium uppercase tracking-wider text-muted-foreground">
                        Headline
                      </p>
                      <p className="mt-1 font-medium leading-snug">{out.headline}</p>
                    </div>
                    <div>
                      <p className="text-2xs font-medium uppercase tracking-wider text-muted-foreground">
                        About
                      </p>
                      <p className="mt-1 whitespace-pre-wrap text-sm leading-relaxed">{out.about}</p>
                    </div>
                    {out.suggestions?.length > 0 && (
                      <div className="rounded-lg border border-border bg-secondary/50 p-4">
                        <p className="text-2xs font-medium uppercase tracking-wider text-muted-foreground">
                          Notes
                        </p>
                        <ul className="mt-2 space-y-1.5 text-sm text-foreground/90">
                          {out.suggestions.map((s, i) => (
                            <li key={i}>· {s}</li>
                          ))}
                        </ul>
                      </div>
                    )}
                  </div>
                )}
              </CardContent>
            </Card>
          </motion.div>
        </div>
      </div>
    </PageShell>
  );
}
