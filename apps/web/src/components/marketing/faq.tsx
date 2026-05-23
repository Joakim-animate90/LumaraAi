"use client";
import * as React from "react";
import { ChevronDown } from "lucide-react";
import { cn } from "@/lib/utils";

const ITEMS = [
  {
    q: "Does Lumara invent things I've never done?",
    a: "No. The prompts are strictly grounded in your input. If a fact isn't in your resume, it won't appear in the rewrite.",
  },
  {
    q: "Which AI providers do you use?",
    a: "Claude Opus 4 and GPT-4o, per task. You can switch providers per engine without leaving Pro.",
  },
  {
    q: "How does the ATS score work?",
    a: "We score on keyword match, structure, results-driven bullets, and length. Same heuristics as commercial ATS tools.",
  },
  {
    q: "Can I export to PDF?",
    a: "Yes — clean, single-column, ATS-readable PDFs are one click from the editor.",
  },
  {
    q: "What's the refund policy?",
    a: "Full refund within 14 days, no questions asked. We mean it.",
  },
];

export function FAQ() {
  const [open, setOpen] = React.useState<number | null>(0);
  return (
    <section id="faq" className="border-t border-border bg-background">
      <div className="container py-20 md:py-28">
        <div className="grid items-start gap-12 lg:grid-cols-[1fr_2fr]">
          <div>
            <p className="text-2xs font-medium uppercase tracking-wider text-primary">FAQ</p>
            <h2 className="mt-3 text-balance text-3xl font-semibold tracking-tight md:text-4xl">
              Questions, answered.
            </h2>
            <p className="mt-4 text-muted-foreground">
              Don't see yours? Email{" "}
              <a href="mailto:hi@lumara.ai" className="text-foreground underline-offset-4 hover:underline">
                hi@lumara.ai
              </a>
              .
            </p>
          </div>

          <ul className="divide-y divide-border rounded-xl border border-border bg-card">
            {ITEMS.map((it, i) => {
              const isOpen = open === i;
              return (
                <li key={it.q}>
                  <button
                    onClick={() => setOpen(isOpen ? null : i)}
                    className="flex w-full items-center justify-between gap-4 px-5 py-5 text-left text-[15px] font-medium"
                  >
                    {it.q}
                    <ChevronDown
                      className={cn(
                        "h-4 w-4 shrink-0 text-muted-foreground transition-transform",
                        isOpen && "rotate-180",
                      )}
                    />
                  </button>
                  <div
                    className={cn(
                      "grid overflow-hidden transition-all duration-300 ease-out",
                      isOpen ? "grid-rows-[1fr] opacity-100" : "grid-rows-[0fr] opacity-0",
                    )}
                  >
                    <div className="min-h-0 overflow-hidden">
                      <p className="px-5 pb-5 text-sm leading-relaxed text-muted-foreground">{it.a}</p>
                    </div>
                  </div>
                </li>
              );
            })}
          </ul>
        </div>
      </div>
    </section>
  );
}
