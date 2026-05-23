"use client";
import * as React from "react";
import { Sparkles, Wand2, Loader2, ArrowRight } from "lucide-react";
import { motion, AnimatePresence } from "framer-motion";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Badge } from "@/components/ui/badge";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import type { ResumeOptimizationOutput } from "@/lib/api/types";

export type Improvement = ResumeOptimizationOutput["improvements"][number];

export function AICopilot({
  targetRole,
  setTargetRole,
  targetCompany,
  setTargetCompany,
  jobDescription,
  setJobDescription,
  onOptimize,
  loading,
  improvements,
  missingKeywords,
}: {
  targetRole: string;
  setTargetRole: (v: string) => void;
  targetCompany: string;
  setTargetCompany: (v: string) => void;
  jobDescription: string;
  setJobDescription: (v: string) => void;
  onOptimize: () => void;
  loading: boolean;
  improvements: Improvement[];
  missingKeywords: string[];
}) {
  return (
    <aside className="flex h-full flex-col overflow-y-auto border-l border-border bg-card/40">
      <div className="border-b border-border p-5">
        <div className="flex items-center gap-2">
          <div className="inline-flex h-7 w-7 items-center justify-center rounded-md bg-primary/10 text-primary ring-1 ring-primary/20">
            <Sparkles className="h-3.5 w-3.5" />
          </div>
          <h2 className="text-[15px] font-semibold tracking-tight">AI Copilot</h2>
        </div>
        <p className="mt-1.5 text-xs text-muted-foreground">
          Tell Lumara who you're targeting. It rewrites with your real experience.
        </p>
      </div>

      <Tabs defaultValue="target" className="flex flex-1 flex-col">
        <div className="border-b border-border px-5 pt-3">
          <TabsList className="grid w-full grid-cols-2">
            <TabsTrigger value="target">Target</TabsTrigger>
            <TabsTrigger value="suggestions">
              Suggestions
              {improvements.length > 0 && (
                <Badge variant="primary" className="ml-2">
                  {improvements.length}
                </Badge>
              )}
            </TabsTrigger>
          </TabsList>
        </div>

        <TabsContent value="target" className="flex-1 px-5 py-5">
          <div className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="target_role">Target role</Label>
              <Input
                id="target_role"
                placeholder="Senior Backend Engineer"
                value={targetRole}
                onChange={(e) => setTargetRole(e.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="target_company">Target company (optional)</Label>
              <Input
                id="target_company"
                placeholder="Stripe"
                value={targetCompany}
                onChange={(e) => setTargetCompany(e.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="jd">Job description (optional)</Label>
              <Textarea
                id="jd"
                placeholder="Paste the JD for sharper targeting…"
                value={jobDescription}
                onChange={(e) => setJobDescription(e.target.value)}
                rows={8}
              />
            </div>
            <Button
              onClick={onOptimize}
              loading={loading}
              disabled={!targetRole.trim()}
              className="w-full"
              size="lg"
            >
              {!loading && <Wand2 />}
              {loading ? "Optimizing…" : "Optimize for ATS"}
            </Button>
            <p className="text-2xs text-muted-foreground">
              Optimization runs as a background job. You can keep editing while it works.
            </p>
          </div>
        </TabsContent>

        <TabsContent value="suggestions" className="flex-1 px-5 py-5">
          {improvements.length === 0 && !loading && (
            <p className="text-sm text-muted-foreground">
              Run an optimization to see line-by-line suggestions here.
            </p>
          )}
          {loading && (
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" /> Working…
            </div>
          )}
          {missingKeywords.length > 0 && (
            <div className="mb-5">
              <p className="mb-2 text-2xs font-medium uppercase tracking-wider text-muted-foreground">
                Missing keywords
              </p>
              <div className="flex flex-wrap gap-1.5">
                {missingKeywords.map((k) => (
                  <Badge key={k} variant="outline">{k}</Badge>
                ))}
              </div>
            </div>
          )}
          <AnimatePresence>
            <ul className="space-y-3">
              {improvements.map((s, i) => (
                <motion.li
                  key={`${s.section}-${i}`}
                  initial={{ opacity: 0, y: 6 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ delay: i * 0.04 }}
                  className="rounded-lg border border-border bg-background p-3.5"
                >
                  <p className="text-2xs font-medium uppercase tracking-wider text-primary">
                    {s.section}
                  </p>
                  <div className="mt-2 space-y-2">
                    <p className="text-xs text-muted-foreground line-through">{s.before}</p>
                    <div className="flex items-start gap-2">
                      <ArrowRight className="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary" />
                      <p className="text-sm">{s.after}</p>
                    </div>
                  </div>
                  <p className="mt-2 text-2xs italic text-muted-foreground">{s.why}</p>
                </motion.li>
              ))}
            </ul>
          </AnimatePresence>
        </TabsContent>
      </Tabs>
    </aside>
  );
}
