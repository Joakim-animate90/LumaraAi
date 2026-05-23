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

const VARIANT: Record<JobStatus, "default" | "primary" | "success" | "warning" | "destructive"> = {
  queued: "default",
  processing: "primary",
  retrying: "warning",
  completed: "success",
  failed: "destructive",
  dead: "destructive",
};

export function JobRow({ job }: { job: AIJob }) {
  return (
    <div className="flex items-center justify-between px-5 py-3.5">
      <div className="min-w-0">
        <div className="flex items-center gap-2">
          <p className="truncate text-sm font-medium">{LABEL[job.type] ?? job.type}</p>
          <span className="text-2xs text-muted-foreground">·</span>
          <p className="text-2xs text-muted-foreground">{formatRelative(job.queued_at)}</p>
        </div>
        {job.provider && (
          <p className="mt-0.5 text-2xs text-muted-foreground">
            {job.provider} · {job.model}
          </p>
        )}
      </div>
      <Badge variant={VARIANT[job.status]} className="capitalize">
        {job.status}
      </Badge>
    </div>
  );
}
