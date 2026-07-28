"use client";
import * as React from "react";
import { useRouter } from "next/navigation";
import { AnimatePresence, motion } from "framer-motion";
import { FileText, Loader2, Sparkles, Upload, X } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useImportResume } from "@/lib/api/hooks";
import { ApiError } from "@/lib/api/client";
import { cn } from "@/lib/utils";

const ACCEPT = ".pdf,application/pdf,.txt,text/plain";
const MAX_BYTES = 10 * 1024 * 1024;

/**
 * Maps an API error code to guidance the user can act on. The server already
 * returns a good message; these add the "what to do next" the codes imply.
 */
const ERROR_HINTS: Record<string, string> = {
  password_protected: "Remove the password in your PDF reader, then upload again.",
  no_text_layer: "This looks like a scan. Export a text-based PDF from the original document.",
  ocr_failed: "We couldn't read the text in that scan. A clearer scan or a text PDF will work.",
  corrupt_document: "Try re-exporting the file as a PDF.",
  unsupported_format: "Upload a PDF.",
  file_too_large: "The limit is 10 MB.",
  quota_exceeded: "You've used your imports for this month. Upgrade to continue.",
};

/** Stages shown while the import runs, so a long wait doesn't look stalled. */
const STAGES = [
  "Reading your document…",
  "Extracting your experience…",
  "Normalizing sections…",
  "Standardizing the format…",
];

export function ResumeUploadDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const router = useRouter();
  const importResume = useImportResume();

  const [file, setFile] = React.useState<File | null>(null);
  const [dragging, setDragging] = React.useState(false);
  const [optimize, setOptimize] = React.useState(true);
  const [targetRole, setTargetRole] = React.useState("");
  const [stage, setStage] = React.useState(0);
  const inputRef = React.useRef<HTMLInputElement>(null);
  const abortRef = React.useRef<AbortController | null>(null);

  const busy = importResume.isPending;

  // Advance the progress copy while the job runs. Purely cosmetic — the real
  // completion signal is the job poll.
  React.useEffect(() => {
    if (!busy) {
      setStage(0);
      return;
    }
    const t = setInterval(() => setStage((s) => Math.min(s + 1, STAGES.length - 1)), 3500);
    return () => clearInterval(t);
  }, [busy]);

  // Cancel an in-flight import if the dialog closes.
  React.useEffect(() => {
    if (!open && abortRef.current) {
      abortRef.current.abort();
      abortRef.current = null;
    }
  }, [open]);

  function choose(f: File | undefined | null) {
    if (!f) return;
    if (f.size === 0) {
      toast.error("That file is empty.");
      return;
    }
    if (f.size > MAX_BYTES) {
      toast.error("That file is larger than 10 MB.");
      return;
    }
    setFile(f);
  }

  async function submit() {
    if (!file) return;
    const controller = new AbortController();
    abortRef.current = controller;

    try {
      const result = await importResume.mutateAsync({
        file,
        optimize,
        targetRole: targetRole.trim() || undefined,
        signal: controller.signal,
      });

      for (const w of result.warnings ?? []) toast.warning(w);
      toast.success("Résumé imported");
      onOpenChange(false);
      setFile(null);

      if (result.resume_id) router.push(`/resumes/${result.resume_id}`);
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      const err = e as ApiError;
      const hint = err.code ? ERROR_HINTS[err.code] : undefined;
      toast.error(err.message || "Import failed", { description: hint });
    } finally {
      abortRef.current = null;
    }
  }

  return (
    <Dialog open={open} onOpenChange={(o) => !busy && onOpenChange(o)}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Import a résumé</DialogTitle>
          <DialogDescription>
            Upload a PDF and Lumara converts it into the standard format — your facts,
            reorganized and polished.
          </DialogDescription>
        </DialogHeader>

        <AnimatePresence mode="wait">
          {busy ? (
            <motion.div
              key="working"
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              className="flex flex-col items-center gap-3 rounded-lg border border-border bg-card/60 p-8 text-center"
            >
              <Loader2 className="h-6 w-6 animate-spin text-primary" />
              <motion.p key={stage} initial={{ opacity: 0, y: 4 }} animate={{ opacity: 1, y: 0 }}
                className="text-sm font-medium">
                {STAGES[stage]}
              </motion.p>
              <p className="text-2xs text-muted-foreground">
                This usually takes 15–30 seconds. You can keep this open.
              </p>
            </motion.div>
          ) : (
            <motion.div key="form" initial={{ opacity: 0 }} animate={{ opacity: 1 }} className="space-y-4">
              <div
                role="button"
                tabIndex={0}
                onClick={() => inputRef.current?.click()}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") inputRef.current?.click();
                }}
                onDragOver={(e) => {
                  e.preventDefault();
                  setDragging(true);
                }}
                onDragLeave={() => setDragging(false)}
                onDrop={(e) => {
                  e.preventDefault();
                  setDragging(false);
                  choose(e.dataTransfer.files?.[0]);
                }}
                className={cn(
                  "flex cursor-pointer flex-col items-center justify-center rounded-xl border-2 border-dashed p-8 text-center transition-colors",
                  dragging
                    ? "border-primary bg-primary/5"
                    : "border-border hover:border-primary/50 hover:bg-accent/40",
                )}
              >
                <input
                  ref={inputRef}
                  type="file"
                  accept={ACCEPT}
                  className="sr-only"
                  onChange={(e) => choose(e.target.files?.[0])}
                />
                {file ? (
                  <div className="flex w-full items-center gap-3 text-left">
                    <span className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-md bg-primary/10 text-primary">
                      <FileText className="h-4 w-4" />
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-medium">{file.name}</p>
                      <p className="text-2xs text-muted-foreground">
                        {(file.size / 1024).toFixed(0)} KB
                      </p>
                    </div>
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label="Remove file"
                      onClick={(e) => {
                        e.stopPropagation();
                        setFile(null);
                        if (inputRef.current) inputRef.current.value = "";
                      }}
                    >
                      <X className="h-4 w-4" />
                    </Button>
                  </div>
                ) : (
                  <>
                    <Upload className="h-6 w-6 text-muted-foreground" />
                    <p className="mt-3 text-sm font-medium">
                      Drop your résumé here, or click to browse
                    </p>
                    <p className="mt-1 text-2xs text-muted-foreground">PDF up to 10 MB</p>
                  </>
                )}
              </div>

              <div className="flex items-center justify-between gap-4 rounded-lg border border-border p-3.5">
                <div className="min-w-0">
                  <p className="text-sm font-medium">Optimize after importing</p>
                  <p className="text-2xs text-muted-foreground">
                    Rewrites weak bullets. Never invents facts.
                  </p>
                </div>
                <Switch checked={optimize} onCheckedChange={setOptimize} aria-label="Optimize after import" />
              </div>

              {optimize && (
                <div className="space-y-1.5">
                  <Label htmlFor="import-role">Target role (optional)</Label>
                  <Input
                    id="import-role"
                    value={targetRole}
                    onChange={(e) => setTargetRole(e.target.value)}
                    placeholder="Senior Backend Engineer"
                  />
                </div>
              )}

              <Button onClick={submit} disabled={!file} size="lg" className="w-full">
                <Sparkles />
                Import résumé
              </Button>
            </motion.div>
          )}
        </AnimatePresence>
      </DialogContent>
    </Dialog>
  );
}
