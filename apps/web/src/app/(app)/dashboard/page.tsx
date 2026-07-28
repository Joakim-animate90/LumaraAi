"use client";
import Link from "next/link";
import { ArrowRight, FileText, MessagesSquare, Sparkles, Target } from "lucide-react";
import { PageHeader, PageShell } from "@/components/app/page-header";
import { ScoreCard } from "@/components/app/score-card";
import { JobRow } from "@/components/app/job-row";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty";
import { useJobs, useMe, useResumes } from "@/lib/api/hooks";

export default function DashboardPage() {
  const { data: user } = useMe();
  const { data: jobs, isLoading: jobsLoading } = useJobs();
  const { data: resumes } = useResumes();

  const firstName = user?.display_name?.split(" ")[0];

  const scored = (resumes ?? []).filter((r) => r.ats_score != null);
  const bestAts = scored.length
    ? Math.round(Math.max(...scored.map((r) => r.ats_score as number)))
    : null;
  const completed = (jobs ?? []).filter((j) => j.status === "completed").length;
  const inFlight = (jobs ?? []).filter((j) =>
    ["queued", "processing", "retrying"].includes(j.status),
  ).length;

  return (
    <PageShell>
      <PageHeader
        title={firstName ? `Welcome back, ${firstName}.` : "Welcome back."}
        description="Pick up where you left off, or kick off something new."
      />

      <div className="mt-7 grid gap-4 md:grid-cols-3">
        {bestAts != null ? (
          <ScoreCard
            label="Resume readiness"
            value={bestAts}
            hint="Best ATS score across your resumes"
          />
        ) : (
          <StatCard
            label="Resume readiness"
            value="—"
            hint="Run an optimization to get your first ATS score"
          />
        )}
        <StatCard
          label="Resumes"
          value={resumes ? String(resumes.length) : "—"}
          hint="Tailored variants you're maintaining"
        />
        <StatCard
          label="AI runs"
          value={jobs ? String(jobs.length) : "—"}
          hint={
            jobs
              ? `${completed} completed${inFlight ? ` · ${inFlight} in flight` : ""}`
              : "Recent background work"
          }
        />
      </div>

      <div className="mt-8 grid gap-4 lg:grid-cols-3">
        <ActionCard
          href="/resumes"
          icon={<FileText className="h-4 w-4" />}
          title="Import or edit a resume"
          body="Upload a PDF and we'll standardize it automatically."
        />
        <ActionCard
          href="/tailor"
          icon={<Target className="h-4 w-4" />}
          title="Tailor to a job"
          body="Match your resume to a posting, truthfully."
        />
        <ActionCard
          href="/interview"
          icon={<MessagesSquare className="h-4 w-4" />}
          title="Drill interviews"
          body="STAR answers grounded in your real experience."
        />
      </div>

      <div className="mt-8 grid gap-4 lg:grid-cols-[2fr_1fr]">
        <Card>
          <CardHeader className="flex-row items-center justify-between">
            <div>
              <CardTitle>Recent AI work</CardTitle>
              <CardDescription>Your latest background runs, newest first.</CardDescription>
            </div>
          </CardHeader>
          <CardContent className="px-0">
            {jobsLoading ? (
              <div className="space-y-2 px-5">
                {Array.from({ length: 4 }).map((_, i) => (
                  <Skeleton key={i} className="h-12 w-full" />
                ))}
              </div>
            ) : !jobs || jobs.length === 0 ? (
              <div className="px-5">
                <EmptyState
                  icon={<Sparkles className="h-5 w-5" />}
                  title="No AI runs yet"
                  description="Kick off your first run from an action above. Each one shows up here as it finishes."
                />
              </div>
            ) : (
              <ul className="divide-y divide-border">
                {jobs.slice(0, 6).map((j) => (
                  <li key={j.id}>
                    <JobRow job={j} />
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Your resumes</CardTitle>
            <CardDescription>The variants you're maintaining.</CardDescription>
          </CardHeader>
          <CardContent className="px-0">
            {!resumes || resumes.length === 0 ? (
              <div className="px-5">
                <EmptyState
                  title="No resumes yet"
                  description="Create your first one to start tailoring."
                  action={
                    <Link
                      href="/resumes"
                      className="text-sm text-primary underline-offset-4 hover:underline"
                    >
                      Create resume →
                    </Link>
                  }
                />
              </div>
            ) : (
              <ul className="divide-y divide-border">
                {resumes.slice(0, 5).map((r) => (
                  <li key={r.id}>
                    <Link
                      href={`/resumes/${r.id}`}
                      className="flex items-center justify-between gap-3 px-5 py-3.5 transition-colors hover:bg-accent/50"
                    >
                      <div className="min-w-0">
                        <div className="truncate text-sm font-medium">{r.title}</div>
                        <div className="text-2xs text-muted-foreground">
                          Updated {new Date(r.updated_at).toLocaleDateString()}
                        </div>
                      </div>
                      <span className="font-mono text-sm tabular-nums text-muted-foreground">
                        {r.ats_score ?? "—"}
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>
    </PageShell>
  );
}

function StatCard({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <Card className="p-5">
      <span className="text-sm text-muted-foreground">{label}</span>
      <div className="mt-2 flex items-baseline gap-1">
        <span className="font-mono text-3xl font-semibold tracking-tight">{value}</span>
      </div>
      {hint && <p className="mt-3 text-2xs text-muted-foreground">{hint}</p>}
    </Card>
  );
}

function ActionCard({
  href,
  icon,
  title,
  body,
}: {
  href: string;
  icon: React.ReactNode;
  title: string;
  body: string;
}) {
  return (
    <Link
      href={href}
      className="group rounded-xl border border-border bg-card p-5 shadow-elev-1 transition-all hover:-translate-y-0.5 hover:shadow-elev-2"
    >
      <div className="inline-flex h-9 w-9 items-center justify-center rounded-md bg-primary/10 text-primary ring-1 ring-primary/20">
        {icon}
      </div>
      <h3 className="mt-4 text-[15px] font-semibold tracking-tight">{title}</h3>
      <p className="mt-1 text-sm text-muted-foreground">{body}</p>
      <div className="mt-4 inline-flex items-center gap-1 text-sm font-medium text-primary">
        Start <ArrowRight className="h-4 w-4 transition-transform group-hover:translate-x-0.5" />
      </div>
    </Link>
  );
}
