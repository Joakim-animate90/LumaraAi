"use client";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { FileText, Plus, MoreHorizontal, Trash2 } from "lucide-react";
import { motion } from "framer-motion";
import { PageHeader, PageShell } from "@/components/app/page-header";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty";
import { useCreateResume, useDeleteResume, useResumes } from "@/lib/api/hooks";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { formatRelative } from "@/lib/utils";
import { toast } from "sonner";

export default function ResumesPage() {
  const router = useRouter();
  const { data, isLoading } = useResumes();
  const create = useCreateResume();
  const del = useDeleteResume();

  async function createNew() {
    const r = await create.mutateAsync({ title: "Untitled resume" });
    router.push(`/resumes/${r.id}`);
  }

  return (
    <PageShell>
      <PageHeader
        title="Resumes"
        description="Maintain tailored variants per role. Edit live, optimize on demand."
        actions={
          <Button onClick={createNew} loading={create.isPending}>
            <Plus />
            New resume
          </Button>
        }
      />

      <div className="mt-8">
        {isLoading ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-40 w-full rounded-xl" />
            ))}
          </div>
        ) : !data || data.length === 0 ? (
          <EmptyState
            icon={<FileText className="h-5 w-5" />}
            title="No resumes yet"
            description="Start from scratch or paste in your existing resume. We'll handle the formatting."
            action={
              <Button onClick={createNew} loading={create.isPending}>
                <Plus />
                Create your first resume
              </Button>
            }
          />
        ) : (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {data.map((r, i) => (
              <motion.div
                key={r.id}
                initial={{ opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ delay: i * 0.03 }}
              >
                <Card className="group h-full transition-shadow hover:shadow-elev-2">
                  <Link href={`/resumes/${r.id}`} className="block p-5">
                    <div className="flex items-start justify-between">
                      <div className="inline-flex h-9 w-9 items-center justify-center rounded-md bg-secondary text-secondary-foreground">
                        <FileText className="h-4 w-4" />
                      </div>
                      <ResumeMenu
                        onDelete={async () => {
                          await del.mutateAsync(r.id);
                          toast.success("Resume deleted");
                        }}
                      />
                    </div>
                    <h3 className="mt-4 truncate text-[15px] font-semibold tracking-tight">
                      {r.title}
                    </h3>
                    <p className="mt-1 text-2xs text-muted-foreground">
                      Updated {formatRelative(r.updated_at)}
                    </p>
                    <div className="mt-5 flex items-end justify-between">
                      <div>
                        <p className="text-2xs uppercase tracking-wider text-muted-foreground">
                          ATS score
                        </p>
                        <p className="font-mono text-2xl font-semibold tabular-nums">
                          {r.ats_score ?? "—"}
                        </p>
                      </div>
                      <span className="text-sm text-primary opacity-0 transition-opacity group-hover:opacity-100">
                        Open →
                      </span>
                    </div>
                  </Link>
                </Card>
              </motion.div>
            ))}
          </div>
        )}
      </div>
    </PageShell>
  );
}

function ResumeMenu({ onDelete }: { onDelete: () => void }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild onClick={(e) => e.preventDefault()}>
        <Button
          variant="ghost"
          size="icon"
          className="h-7 w-7 opacity-0 group-hover:opacity-100"
          aria-label="More"
          onClick={(e) => e.preventDefault()}
        >
          <MoreHorizontal className="h-4 w-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem
          onSelect={(e) => {
            e.preventDefault();
            onDelete();
          }}
          className="text-destructive focus:bg-destructive/10 focus:text-destructive"
        >
          <Trash2 />
          Delete
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
