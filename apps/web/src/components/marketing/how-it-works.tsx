"use client";
import { motion } from "framer-motion";
import { Upload, Wand2, Send } from "lucide-react";

const STEPS = [
  {
    icon: Upload,
    title: "Paste your resume",
    body: "Import existing or start from a profile. We never touch what isn't yours.",
  },
  {
    icon: Wand2,
    title: "Pick the role",
    body: "Tell Lumara who you're targeting. Optionally paste the JD.",
  },
  {
    icon: Send,
    title: "Ship the application",
    body: "Get an ATS-tuned resume, polished LinkedIn, and drilled answers in minutes.",
  },
];

export function HowItWorks() {
  return (
    <section id="how" className="border-t border-border bg-background">
      <div className="container py-20 md:py-28">
        <div className="grid items-start gap-12 lg:grid-cols-[1fr_1.2fr]">
          <div>
            <p className="text-2xs font-medium uppercase tracking-wider text-primary">
              How it works
            </p>
            <h2 className="mt-3 text-balance text-3xl font-semibold tracking-tight md:text-4xl">
              Three steps. Real polish.
            </h2>
            <p className="mt-4 max-w-md text-muted-foreground">
              No back-and-forth with prompts. Lumara reads your work, understands the
              target, and produces output you can actually send.
            </p>
          </div>

          <ol className="relative space-y-1">
            <div className="absolute left-[15px] top-2 h-[calc(100%-2rem)] w-px bg-border" />
            {STEPS.map((s, i) => (
              <motion.li
                key={s.title}
                initial={{ opacity: 0, y: 10 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true, margin: "-60px" }}
                transition={{ duration: 0.45, delay: i * 0.08 }}
                className="relative flex items-start gap-5 rounded-lg px-3 py-4 transition-colors hover:bg-accent/40"
              >
                <div className="z-10 inline-flex h-8 w-8 items-center justify-center rounded-md border border-border bg-card text-foreground shadow-elev-1">
                  <s.icon className="h-4 w-4" />
                </div>
                <div>
                  <p className="text-2xs font-medium uppercase tracking-wider text-muted-foreground">
                    Step {i + 1}
                  </p>
                  <h3 className="mt-1 text-[15px] font-semibold tracking-tight">{s.title}</h3>
                  <p className="mt-1 max-w-md text-sm text-muted-foreground">{s.body}</p>
                </div>
              </motion.li>
            ))}
          </ol>
        </div>
      </div>
    </section>
  );
}
