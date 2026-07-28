"use client";
import * as React from "react";
import { Download, FileText, FileType, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useExportResume } from "@/lib/api/hooks";
import type { ExportFormat } from "@/lib/api/types";
import type { ButtonProps } from "@/components/ui/button";

const FORMATS: { id: ExportFormat; label: string; hint: string; icon: React.ReactNode }[] = [
  {
    id: "pdf",
    label: "PDF",
    hint: "Best for applying",
    icon: <FileText className="h-4 w-4" />,
  },
  {
    id: "docx",
    label: "Word (.docx)",
    hint: "Editable",
    icon: <FileType className="h-4 w-4" />,
  },
  {
    id: "txt",
    label: "Plain text",
    hint: "For paste-in forms",
    icon: <FileText className="h-4 w-4" />,
  },
];

/**
 * Downloads the résumé in a chosen format.
 *
 * The request needs an Authorization header, so this cannot be a plain link —
 * the hook fetches the bytes and saves them client-side.
 */
export function DownloadMenu({
  resumeId,
  disabled,
  variant = "outline",
  size,
  label = "Download",
}: {
  resumeId: string;
  disabled?: boolean;
  variant?: ButtonProps["variant"];
  size?: ButtonProps["size"];
  label?: string;
}) {
  const exportResume = useExportResume();
  const [pending, setPending] = React.useState<ExportFormat | null>(null);

  async function download(format: ExportFormat) {
    setPending(format);
    try {
      await exportResume.mutateAsync({ id: resumeId, format });
      toast.success(`Downloaded as ${format.toUpperCase()}`);
    } catch (e: any) {
      toast.error(e?.message ?? "Download failed");
    } finally {
      setPending(null);
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant={variant} size={size} disabled={disabled || pending !== null}>
          {pending ? <Loader2 className="animate-spin" /> : <Download />}
          {label}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuLabel className="text-2xs font-normal text-muted-foreground">
          Download as
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        {FORMATS.map((f) => (
          <DropdownMenuItem
            key={f.id}
            onSelect={(e) => {
              e.preventDefault();
              download(f.id);
            }}
            className="gap-2"
          >
            {f.icon}
            <span className="flex-1">{f.label}</span>
            <span className="text-2xs text-muted-foreground">{f.hint}</span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
