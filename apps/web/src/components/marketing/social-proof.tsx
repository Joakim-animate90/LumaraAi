"use client";
import { motion } from "framer-motion";

const LOGOS = ["Stripe", "Datadog", "Linear", "Vercel", "Notion", "Cloudflare", "Figma", "OpenAI"];

const TESTIMONIALS = [
  {
    quote:
      "I rewrote my resume on Lumara on a Monday. I had three onsites by Friday.",
    name: "Priya M.",
    role: "Senior Software Engineer",
  },
  {
    quote:
      "It's the first AI tool that didn't lie about my experience. It just made me sound like a more confident version of myself.",
    name: "Marcus T.",
    role: "Product Manager",
  },
  {
    quote:
      "The interview drills were terrifyingly accurate. Half the questions I got in my Datadog loop were variations of what Lumara generated.",
    name: "Aisha K.",
    role: "Site Reliability Engineer",
  },
];

const METRICS = [
  { value: "50K+", label: "applications optimized" },
  { value: "3.2×", label: "more interviews booked" },
  { value: "87", label: "avg ATS score" },
  { value: "<60s", label: "from input to output" },
];

export function SocialProof() {
  return (
    <section className="border-t border-border bg-background">
      <div className="container py-20 md:py-28">
        <div className="mx-auto max-w-2xl text-center">
          <p className="text-sm text-muted-foreground">
            Trusted by people who work at fast-moving companies
          </p>
        </div>

        <div className="mt-8 grid grid-cols-2 items-center gap-x-8 gap-y-6 opacity-60 sm:grid-cols-4 lg:grid-cols-8">
          {LOGOS.map((l) => (
            <div
              key={l}
              className="text-center text-[15px] font-semibold tracking-tight text-muted-foreground"
            >
              {l}
            </div>
          ))}
        </div>

        <div className="mt-16 grid grid-cols-2 gap-6 rounded-xl border border-border bg-card p-6 md:grid-cols-4">
          {METRICS.map((m) => (
            <div key={m.label}>
              <div className="font-mono text-3xl font-semibold tracking-tight">{m.value}</div>
              <div className="mt-1 text-sm text-muted-foreground">{m.label}</div>
            </div>
          ))}
        </div>

        <div className="mt-16 grid gap-5 md:grid-cols-3">
          {TESTIMONIALS.map((t, i) => (
            <motion.figure
              key={t.name}
              initial={{ opacity: 0, y: 10 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true, margin: "-60px" }}
              transition={{ duration: 0.4, delay: i * 0.05 }}
              className="rounded-xl border border-border bg-card p-6 shadow-elev-1"
            >
              <blockquote className="text-[15px] leading-relaxed text-foreground">
                "{t.quote}"
              </blockquote>
              <figcaption className="mt-5 flex items-center gap-3">
                <div className="h-8 w-8 rounded-full bg-gradient-to-br from-primary/20 to-primary/5 ring-1 ring-primary/20" />
                <div>
                  <div className="text-sm font-medium">{t.name}</div>
                  <div className="text-2xs text-muted-foreground">{t.role}</div>
                </div>
              </figcaption>
            </motion.figure>
          ))}
        </div>
      </div>
    </section>
  );
}
