"use client";
import Link from "next/link";
import { motion } from "framer-motion";
import { ArrowRight, ShieldCheck } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ResumeTransformPreview } from "./resume-transform-preview";

export function Hero() {
  return (
    <section className="relative isolate overflow-hidden">
      {/* Subtle background: grid masked to a radial soft */}
      <div className="pointer-events-none absolute inset-0 -z-10">
        <div className="absolute inset-0 bg-grid mask-radial opacity-60" />
        <div className="absolute inset-x-0 top-0 -z-10 h-[600px] bg-[radial-gradient(closest-side_at_50%_0%,hsl(var(--primary)/0.10),transparent)]" />
      </div>

      <div className="container pt-20 pb-16 md:pt-28 md:pb-24">
        <motion.div
          initial={{ opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.5, ease: "easeOut" }}
          className="mx-auto max-w-3xl text-center"
        >
          <Link
            href="#changelog"
            className="inline-flex items-center gap-2 rounded-full border border-border bg-background/60 px-3 py-1 text-xs text-muted-foreground backdrop-blur transition-colors hover:text-foreground"
          >
            <span className="relative inline-flex h-1.5 w-1.5">
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-primary opacity-60" />
              <span className="relative inline-flex h-1.5 w-1.5 rounded-full bg-primary" />
            </span>
            New: AI-grounded interview coach
            <ArrowRight className="h-3 w-3" />
          </Link>

          <h1 className="mt-7 text-balance text-4xl font-semibold tracking-tightest sm:text-5xl md:text-6xl">
            Clarity for your career.
            <br />
            <span className="text-muted-foreground">Powered by AI.</span>
          </h1>

          <p className="mx-auto mt-5 max-w-xl text-pretty text-base text-muted-foreground md:text-lg">
            Rewrite your resume for the ATS, polish your LinkedIn, and prep interview
            answers grounded in your real experience.
          </p>

          <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <Button asChild size="lg" className="group">
              <Link href="/login">
                Start free
                <ArrowRight className="transition-transform group-hover:translate-x-0.5" />
              </Link>
            </Button>
            <Button asChild size="lg" variant="outline">
              <Link href="#features">See features</Link>
            </Button>
          </div>

          <p className="mt-6 inline-flex items-center justify-center gap-1.5 text-2xs text-muted-foreground">
            <ShieldCheck className="h-3.5 w-3.5" />
            OAuth only · No passwords · No credit card
          </p>
        </motion.div>

        <motion.div
          initial={{ opacity: 0, y: 24 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.6, delay: 0.15, ease: "easeOut" }}
          className="mx-auto mt-16 max-w-5xl"
        >
          <ResumeTransformPreview />
        </motion.div>
      </div>
    </section>
  );
}
