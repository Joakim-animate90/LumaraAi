import { FileText, Linkedin, MessagesSquare, Sparkles, BarChart3 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { formatRelative } from "@/lib/utils";
import type { AIJob, JobStatus } from "@/lib/api/types";

const LABEL: Record<string, string> = {
  resume_generation: "Generated resume",
  resume_optimization: "Optimized resume",
  linkedin_optimization: "Optimized LinkedIn",
  interview_generation: "Generated interview set",
  career_report: "Career report",
};

const ICON: Record<string, React.ReactNode> = {
  resume_generation: <Sparkles className="h-3.5 w-3.5" />,
  resume_optimization: <FileText className="h-3.5 w-3.5" />,
  linkedin_optimization: <Linkedin className="h-3.5 w-3.5" />,
  interview_generation: <MessagesSquare className="h-3.5 w-3.5" />,
  career_report: <BarChart3 className="h-3.5 w-3.5" />,
};

const VARIANT: Record<JobStatus, "default" | "primary" | "success" | "warning" | "destructive"> = {
  queued: "default",
  processing: "primary",
  retrying: "warning",
  completed: "success",
  failed: "destructive",
  dead: "destructive",
};

const LIVE_STATUSES: JobStatus[] = ["queued", "processing", "retrying"];

export function JobRow({ job }: { job: AIJob }) {
  const live = LIVE_STATUSES.includes(job.status);
  return (
    <div className="flex items-center justify-between gap-3 px-5 py-3.5 transition-colors hover:bg-accent/40">
      <div className="flex min-w-0 items-center gap-3">
        <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-secondary text-secondary-foreground">
          {ICON[job.type] ?? <Sparkles className="h-3.5 w-3.5" />}
        </span>
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <p className="truncate text-sm font-medium">{LABEL[job.type] ?? job.type}</p>
            <span className="text-2xs text-muted-foreground">·</span>
            <p className="whitespace-nowrap text-2xs text-muted-foreground">
              {formatRelative(job.queued_at)}
            </p>
          </div>
          {job.provider && (
            <p className="mt-0.5 truncate text-2xs text-muted-foreground">
              {job.provider} · {job.model}
            </p>
          )}
        </div>
      </div>
      <Badge variant={VARIANT[job.status]} className="shrink-0 capitalize">
        {live && (
          <span className="relative mr-0.5 inline-flex h-1.5 w-1.5">
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-current opacity-60" />
            <span className="relative inline-flex h-1.5 w-1.5 rounded-full bg-current" />
          </span>
        )}
        {job.status}
      </Badge>
    </div>
  );
}
