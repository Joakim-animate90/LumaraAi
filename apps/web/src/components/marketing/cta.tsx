"use client";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Button } from "@/components/ui/button";

export function CTA() {
  return (
    <section className="border-t border-border bg-background">
      <div className="container py-20 md:py-28">
        <div className="relative isolate overflow-hidden rounded-2xl border border-border bg-card px-8 py-16 text-center md:px-16">
          <div className="absolute inset-0 -z-10 bg-grid opacity-30 mask-fade-bottom" />
          <div className="absolute inset-x-0 top-0 -z-10 h-40 bg-[radial-gradient(closest-side_at_50%_0%,hsl(var(--primary)/0.15),transparent)]" />

          <h2 className="text-balance text-3xl font-semibold tracking-tight md:text-5xl">
            Your next role is one prompt away.
          </h2>
          <p className="mx-auto mt-4 max-w-lg text-pretty text-muted-foreground">
            Join 50,000+ professionals using Lumara to land roles faster. Start free —
            you can be done in under a minute.
          </p>
          <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <Button asChild size="lg" className="group">
              <Link href="/login">
                Start free
                <ArrowRight className="transition-transform group-hover:translate-x-0.5" />
              </Link>
            </Button>
            <Button asChild size="lg" variant="outline">
              <Link href="#pricing">See pricing</Link>
            </Button>
          </div>
        </div>
      </div>
    </section>
  );
}
