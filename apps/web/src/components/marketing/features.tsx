"use client";
import { motion } from "framer-motion";
import { FileText, Linkedin, MessagesSquare, LineChart } from "lucide-react";

const FEATURES = [
  {
    icon: FileText,
    title: "ATS-grade resumes",
    body: "Generate or rewrite resumes that pass screening. Results-driven bullets, role-specific keywords, single-page polish.",
  },
  {
    icon: Linkedin,
    title: "LinkedIn that gets seen",
    body: "Headlines and About sections tuned for recruiter search — without losing your voice.",
  },
  {
    icon: MessagesSquare,
    title: "Interview drills",
    body: "STAR-format answers grounded only in your real experience. Eight high-signal questions per role.",
  },
  {
    icon: LineChart,
    title: "Career readiness score",
    body: "One number across resume, LinkedIn, and interview fluency. Track progress weekly.",
  },
];

export function Features() {
  return (
    <section id="features" className="border-t border-border bg-background">
      <div className="container py-20 md:py-28">
        <div className="mx-auto max-w-2xl text-center">
          <p className="text-2xs font-medium uppercase tracking-wider text-primary">
            Everything you need
          </p>
          <h2 className="mt-3 text-balance text-3xl font-semibold tracking-tight md:text-4xl">
            Every part of the job hunt, in one workspace.
          </h2>
          <p className="mt-4 text-muted-foreground">
            Built like a tool you'd actually want to open. No bloated dashboards. No filler.
          </p>
        </div>

        <div className="mt-14 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {FEATURES.map((f, i) => (
            <motion.div
              key={f.title}
              initial={{ opacity: 0, y: 12 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true, margin: "-80px" }}
              transition={{ duration: 0.4, delay: i * 0.05 }}
              className="group relative rounded-xl border border-border bg-card p-6 shadow-elev-1 transition-shadow hover:shadow-elev-2"
            >
              <div className="inline-flex h-9 w-9 items-center justify-center rounded-md bg-primary/10 text-primary ring-1 ring-primary/20">
                <f.icon className="h-4 w-4" />
              </div>
              <h3 className="mt-5 text-[15px] font-semibold tracking-tight">{f.title}</h3>
              <p className="mt-2 text-sm leading-6 text-muted-foreground">{f.body}</p>
            </motion.div>
          ))}
        </div>
      </div>
    </section>
  );
}
