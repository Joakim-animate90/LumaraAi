"use client";
import { motion } from "framer-motion";
import { ArrowUpRight } from "lucide-react";
import { cn } from "@/lib/utils";
import { Card } from "@/components/ui/card";

export function ScoreCard({
  label,
  value,
  delta,
  hint,
}: {
  label: string;
  value: number;
  delta?: string;
  hint?: string;
}) {
  const v = Math.max(0, Math.min(100, value));
  return (
    <Card className="p-5">
      <div className="flex items-start justify-between">
        <span className="text-sm text-muted-foreground">{label}</span>
        {delta && (
          <span className="inline-flex items-center gap-0.5 rounded-full bg-success/10 px-1.5 py-0.5 text-2xs font-medium text-success">
            <ArrowUpRight className="h-3 w-3" />
            {delta}
          </span>
        )}
      </div>
      <div className="mt-2 flex items-baseline gap-1">
        <span className="font-mono text-3xl font-semibold tracking-tight">{v}</span>
        <span className="text-sm text-muted-foreground">/ 100</span>
      </div>
      <div className="mt-4 h-1.5 overflow-hidden rounded-full bg-secondary">
        <motion.div
          initial={{ width: 0 }}
          animate={{ width: `${v}%` }}
          transition={{ duration: 0.9, ease: [0.4, 0, 0.2, 1] }}
          className={cn(
            "h-full rounded-full",
            v >= 80 ? "bg-success" : v >= 50 ? "bg-primary" : "bg-warning",
          )}
        />
      </div>
      {hint && <p className="mt-3 text-2xs text-muted-foreground">{hint}</p>}
    </Card>
  );
}
