"use client";
import * as React from "react";
import Link from "next/link";
import { motion } from "framer-motion";
import { ArrowRight, Loader2, Save, ShieldCheck, Target, Wand2 } from "lucide-react";
import { toast } from "sonner";
import { PageHeader, PageShell } from "@/components/app/page-header";
import { ATSReport } from "@/components/app/ats-report";
import { DownloadMenu } from "@/components/app/download-menu";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { EmptyState } from "@/components/ui/empty";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useResumes, useTailorResume } from "@/lib/api/hooks";
import type { TailorResult } from "@/lib/api/types";

const MAX_JD = 50000;

export default function TailorPage() {
  const { data: resumes, isLoading: resumesLoading } = useResumes();
  const tailor = useTailorResume();

  const [resumeId, setResumeId] = React.useState("");
  const [jobDescription, setJobDescription] = React.useState("");
  const [targetRole, setTargetRole] = React.useState("");
  const [targetCompany, setTargetCompany] = React.useState("");
  const [result, setResult] = React.useState<TailorResult | null>(null);
  const abortRef = React.useRef<AbortController | null>(null);

  React.useEffect(() => {
    if (!resumeId && resumes?.[0]) setResumeId(resumes[0].id);
  }, [resumes, resumeId]);

  // Stop polling if the user leaves the page mid-run.
  React.useEffect(() => () => abortRef.current?.abort(), []);

  const canRun = !!resumeId && jobDescription.trim().length > 40;

  async function run(save: boolean) {
    if (!canRun) return;
    const controller = new AbortController();
    abortRef.current = controller;
    setResult(null);

    try {
      const out = await tailor.mutateAsync({
        resumeId,
        jobDescription: jobDescription.trim(),
        targetRole: targetRole.trim() || undefined,
        targetCompany: targetCompany.trim() || undefined,
        save,
        signal: controller.signal,
      });
      setResult(out);

      if (out.fabrications) {
        // The guard caught the model inventing something. The user should know
        // their résumé stayed truthful.
        toast.warning("Some AI suggestions were removed", {
          description: "They weren't supported by your original résumé, so we left them out.",
        });
      }
      toast.success(save ? "Résumé tailored and saved" : "Tailored résumé ready");
    } catch (e: any) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      toast.error(e?.message ?? "Tailoring failed");
    } finally {
      abortRef.current = null;
    }
  }

  const working = tailor.isPending;

  return (
    <PageShell>
      <PageHeader
        title="Tailor to a job"
        description="Paste a job description and Lumara rewrites your résumé to match it — truthfully."
      />

      <div className="mt-7 grid gap-5 lg:grid-cols-[420px_1fr]">
        <div className="space-y-5">
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <Target className="h-4 w-4" /> The role
              </CardTitle>
              <CardDescription>Paste the posting you're applying to.</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="space-y-1.5">
                <Label>Résumé</Label>
                {resumesLoading ? (
                  <div className="h-9 animate-pulse rounded-md bg-secondary" />
                ) : !resumes || resumes.length === 0 ? (
                  <p className="text-sm text-muted-foreground">
                    You have no résumés yet.{" "}
                    <Link href="/resumes" className="text-primary underline-offset-4 hover:underline">
                      Create or import one
                    </Link>
                    .
                  </p>
                ) : (
                  <Select value={resumeId} onValueChange={setResumeId}>
                    <SelectTrigger>
                      <SelectValue placeholder="Select a résumé" />
                    </SelectTrigger>
                    <SelectContent>
                      {resumes.map((r) => (
                        <SelectItem key={r.id} value={r.id}>
                          {r.title}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <div className="space-y-1.5">
                  <Label htmlFor="role">Target role</Label>
                  <Input
                    id="role"
                    value={targetRole}
                    onChange={(e) => setTargetRole(e.target.value)}
                    placeholder="Senior Backend Engineer"
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="company">Company</Label>
                  <Input
                    id="company"
                    value={targetCompany}
                    onChange={(e) => setTargetCompany(e.target.value)}
                    placeholder="Stripe"
                  />
                </div>
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="jd">Job description</Label>
                <Textarea
                  id="jd"
                  value={jobDescription}
                  onChange={(e) => setJobDescription(e.target.value.slice(0, MAX_JD))}
                  rows={12}
                  placeholder="Paste the full posting — requirements, responsibilities, everything."
                />
                <p className="text-2xs text-muted-foreground">
                  {jobDescription.length.toLocaleString()} / {MAX_JD.toLocaleString()}
                  {jobDescription.trim().length > 0 && jobDescription.trim().length <= 40 && (
                    <span className="ml-2 text-warning">Paste a bit more for a good match.</span>
                  )}
                </p>
              </div>

              <div className="flex flex-col gap-2">
                <Button onClick={() => run(false)} loading={working} disabled={!canRun} size="lg">
                  {!working && <Wand2 />}
                  {working ? "Tailoring…" : "Tailor résumé"}
                </Button>
                <Button
                  onClick={() => run(true)}
                  disabled={!canRun || working}
                  variant="outline"
                  size="lg"
                >
                  <Save />
                  Tailor and save over this résumé
                </Button>
              </div>

              <p className="flex items-start gap-1.5 text-2xs text-muted-foreground">
                <ShieldCheck className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                Lumara rewrites how your experience reads. It never adds skills,
                employers, dates, or credentials you don't have.
              </p>
            </CardContent>
          </Card>
        </div>

        <div className="min-w-0">
          {!result && !working && (
            <EmptyState
              icon={<Target className="h-5 w-5" />}
              title="No tailored résumé yet"
              description="Pick a résumé, paste a job description, and Lumara will align your experience to it."
            />
          )}

          {working && (
            <div className="rounded-xl border border-dashed border-border bg-card/40 p-12 text-center">
              <Loader2 className="mx-auto h-6 w-6 animate-spin text-primary" />
              <p className="mt-4 text-sm font-medium">Matching your experience to the role…</p>
              <p className="mt-1 text-2xs text-muted-foreground">
                Parsing the posting, rewriting bullets, and re-scoring. 20–40 seconds.
              </p>
            </div>
          )}

          {result && (
            <motion.div initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }}>
              <Tabs defaultValue="analysis">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <TabsList>
                    <TabsTrigger value="analysis">Analysis</TabsTrigger>
                    <TabsTrigger value="changes">
                      Changes
                      {result.changes?.length > 0 && (
                        <Badge variant="primary" className="ml-2">
                          {result.changes.length}
                        </Badge>
                      )}
                    </TabsTrigger>
                    <TabsTrigger value="preview">Preview</TabsTrigger>
                  </TabsList>
                  {resumeId && <DownloadMenu resumeId={resumeId} />}
                </div>

                <TabsContent value="analysis" className="mt-5">
                  <ATSReport analysis={result.analysis} scoreBefore={result.scoreBefore} />
                </TabsContent>

                <TabsContent value="changes" className="mt-5">
                  <ChangeList result={result} />
                </TabsContent>

                <TabsContent value="preview" className="mt-5">
                  <Card>
                    <CardHeader>
                      <CardTitle>Standardized résumé</CardTitle>
                      <CardDescription>
                        Reverse-chronological — the only format Lumara produces.
                      </CardDescription>
                    </CardHeader>
                    <CardContent>
                      <pre className="overflow-x-auto whitespace-pre-wrap rounded-lg border border-border bg-background p-5 font-mono text-xs leading-relaxed">
                        {result.rendered ?? "No preview available."}
                      </pre>
                    </CardContent>
                  </Card>
                </TabsContent>
              </Tabs>
            </motion.div>
          )}
        </div>
      </div>
    </PageShell>
  );
}

function ChangeList({ result }: { result: TailorResult }) {
  if (!result.changes || result.changes.length === 0) {
    return (
      <EmptyState
        title="No rewrites were needed"
        description="Your résumé already aligned well with this posting."
      />
    );
  }
  return (
    <div className="space-y-4">
      {result.fabrications && (
        <Card className="border-warning/40 bg-warning/[0.04]">
          <CardContent className="p-5">
            <p className="text-sm font-medium">Some suggestions were removed</p>
            <p className="mt-1 text-sm text-muted-foreground">
              The AI proposed additions your original résumé doesn't support, so we stripped
              them before showing you this. Your résumé stays factually accurate.
            </p>
            <div className="mt-3 flex flex-wrap gap-1.5">
              {[
                ...(result.fabrications.added_companies ?? []),
                ...(result.fabrications.added_schools ?? []),
                ...(result.fabrications.added_certifications ?? []),
              ].map((f) => (
                <Badge key={f} variant="warning">
                  {f}
                </Badge>
              ))}
            </div>
          </CardContent>
        </Card>
      )}

      {result.changes.map((c, i) => (
        <motion.div
          key={`${c.section}-${i}`}
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ delay: i * 0.03 }}
        >
          <Card>
            <CardContent className="p-5">
              <p className="text-2xs font-medium uppercase tracking-wider text-primary">
                {c.section}
              </p>
              <div className="mt-3 space-y-2">
                <p className="text-sm text-muted-foreground line-through">{c.before}</p>
                <div className="flex items-start gap-2">
                  <ArrowRight className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                  <p className="text-sm leading-relaxed">{c.after}</p>
                </div>
              </div>
              {c.why && <p className="mt-3 text-2xs italic text-muted-foreground">{c.why}</p>}
            </CardContent>
          </Card>
        </motion.div>
      ))}
    </div>
  );
}
