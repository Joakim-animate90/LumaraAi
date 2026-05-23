"use client";
import Link from "next/link";
import { ArrowRight, FileText, Linkedin, MessagesSquare, Sparkles } from "lucide-react";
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

  return (
    <PageShell>
      <PageHeader
        title={firstName ? `Welcome back, ${firstName}.` : "Welcome back."}
        description="Pick up where you left off, or kick off something new."
      />

      <div className="mt-7 grid gap-4 md:grid-cols-3">
        <ScoreCard label="Resume readiness" value={87} delta="+12" hint="Versus last week" />
        <ScoreCard label="LinkedIn discoverability" value={74} delta="+5" />
        <ScoreCard label="Interview fluency" value={66} delta="+18" />
      </div>

      <div className="mt-8 grid gap-4 lg:grid-cols-3">
        <ActionCard
          href="/resumes"
          icon={<FileText className="h-4 w-4" />}
          title="Optimize a resume"
          body="Rewrite for the ATS in under 60 seconds."
        />
        <ActionCard
          href="/linkedin"
          icon={<Linkedin className="h-4 w-4" />}
          title="Polish LinkedIn"
          body="Headline & About rewritten for recruiter search."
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
              <CardDescription>Updates within the last 30 days.</CardDescription>
            </div>
            <Link
              href="/resumes"
              className="text-sm text-muted-foreground transition-colors hover:text-foreground"
            >
              View all
            </Link>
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
