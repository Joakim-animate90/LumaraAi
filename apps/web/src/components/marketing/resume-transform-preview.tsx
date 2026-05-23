"use client";
import * as React from "react";
import { motion, useInView } from "framer-motion";
import { ArrowRight, FileText, Sparkles, CheckCircle2 } from "lucide-react";

const BEFORE = [
  "• Responsible for engineering team",
  "• Worked on the new platform",
  "• Helped reduce bugs",
  "• Used React and Node.js",
];

const AFTER = [
  "• Led 8 engineers; shipped 4 major releases in 12 months",
  "• Architected v2 platform — cut p95 latency from 1.4s → 280ms",
  "• Cut defect rate 63% by introducing trunk-based CI",
  "• Stack: React, TypeScript, Node.js, Postgres, Redis, AWS",
];

export function ResumeTransformPreview() {
  const ref = React.useRef<HTMLDivElement>(null);
  const inView = useInView(ref, { once: true, margin: "-80px" });
  const [shown, setShown] = React.useState(0);

  React.useEffect(() => {
    if (!inView) return;
    const t = setInterval(() => setShown((s) => Math.min(s + 1, AFTER.length)), 480);
    return () => clearInterval(t);
  }, [inView]);

  return (
    <div ref={ref} className="rounded-xl border border-border bg-card shadow-elev-3">
      <div className="flex items-center justify-between border-b border-border px-5 py-3">
        <div className="flex items-center gap-2 text-xs text-muted-foreground">
          <FileText className="h-3.5 w-3.5" />
          <span>backend_engineer_resume.pdf</span>
        </div>
        <div className="flex items-center gap-3 text-xs">
          <span className="text-muted-foreground">ATS</span>
          <span className="font-mono text-muted-foreground line-through">52</span>
          <ArrowRight className="h-3 w-3 text-muted-foreground" />
          <span className="font-mono font-semibold text-success">94</span>
        </div>
      </div>

      <div className="grid divide-y divide-border md:grid-cols-2 md:divide-x md:divide-y-0">
        <Pane label="Original">
          {BEFORE.map((b, i) => (
            <motion.p
              key={i}
              initial={{ opacity: 0, x: -8 }}
              animate={{ opacity: 1, x: 0 }}
              transition={{ delay: 0.1 + i * 0.06 }}
              className="font-mono text-[12.5px] leading-7 text-muted-foreground"
            >
              {b}
            </motion.p>
          ))}
        </Pane>
        <Pane label="Optimized" accent>
          {AFTER.slice(0, shown).map((b, i) => (
            <motion.p
              key={i}
              initial={{ opacity: 0, x: 8 }}
              animate={{ opacity: 1, x: 0 }}
              className="font-mono text-[12.5px] leading-7 text-foreground"
            >
              {b}
            </motion.p>
          ))}
          {shown < AFTER.length && (
            <div className="mt-1 inline-flex items-center gap-2 text-2xs text-muted-foreground">
              <Sparkles className="h-3 w-3 animate-pulse text-primary" />
              Generating…
            </div>
          )}
          {shown === AFTER.length && (
            <motion.div
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              className="mt-2 inline-flex items-center gap-1.5 text-2xs text-success"
            >
              <CheckCircle2 className="h-3 w-3" />
              ATS-ready
            </motion.div>
          )}
        </Pane>
      </div>
    </div>
  );
}

function Pane({
  label,
  accent,
  children,
}: {
  label: string;
  accent?: boolean;
  children: React.ReactNode;
}) {
  return (
    <div className="relative p-5">
      <div className="mb-3 inline-flex items-center gap-2">
        <span
          className={
            "text-2xs font-medium uppercase tracking-wider " +
            (accent ? "text-primary" : "text-muted-foreground")
          }
        >
          {label}
        </span>
      </div>
      <div className="space-y-1.5">{children}</div>
    </div>
  );
}
