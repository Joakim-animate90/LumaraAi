"use client";
import * as React from "react";
import Link from "next/link";
import { motion } from "framer-motion";
import { Check } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { cn } from "@/lib/utils";

type Tier = {
  name: string;
  description: string;
  priceMonthly: number;
  priceYearly: number;
  cta: string;
  highlight?: boolean;
  features: string[];
};

const TIERS: Tier[] = [
  {
    name: "Free",
    description: "For exploring & one-off use.",
    priceMonthly: 0,
    priceYearly: 0,
    cta: "Get started",
    features: [
      "3 resume optimizations / month",
      "1 LinkedIn polish",
      "1 interview prep set",
      "ATS score",
    ],
  },
  {
    name: "Pro",
    description: "For active job-seekers.",
    priceMonthly: 19,
    priceYearly: 15,
    cta: "Start Pro",
    highlight: true,
    features: [
      "100 resume optimizations / month",
      "20 LinkedIn polishes / month",
      "20 interview prep sets",
      "Career readiness reports",
      "Priority queue",
    ],
  },
  {
    name: "Premium",
    description: "For senior roles & power users.",
    priceMonthly: 49,
    priceYearly: 39,
    cta: "Go Premium",
    features: [
      "Unlimited everything",
      "Claude Opus & GPT-4o models",
      "Concierge interview drills",
      "1-on-1 review credits",
    ],
  },
];

export function Pricing() {
  const [yearly, setYearly] = React.useState(true);
  return (
    <section id="pricing" className="border-t border-border bg-background">
      <div className="container py-20 md:py-28">
        <div className="mx-auto max-w-2xl text-center">
          <p className="text-2xs font-medium uppercase tracking-wider text-primary">Pricing</p>
          <h2 className="mt-3 text-balance text-3xl font-semibold tracking-tight md:text-4xl">
            Simple, honest pricing.
          </h2>
          <p className="mt-4 text-muted-foreground">
            Free forever for early-career. Upgrade when you need more horsepower.
          </p>
          <div className="mt-6 inline-flex items-center gap-3 rounded-full border border-border bg-card px-4 py-2 text-sm">
            <span className={cn(!yearly && "font-medium text-foreground", yearly && "text-muted-foreground")}>Monthly</span>
            <Switch checked={yearly} onCheckedChange={setYearly} aria-label="Toggle yearly billing" />
            <span className={cn(yearly && "font-medium text-foreground", !yearly && "text-muted-foreground")}>
              Yearly
              <span className="ml-1.5 rounded-full bg-success/15 px-1.5 py-0.5 text-2xs font-medium text-success">
                Save 20%
              </span>
            </span>
          </div>
        </div>

        <div className="mt-14 grid gap-5 lg:grid-cols-3">
          {TIERS.map((t, i) => {
            const price = yearly ? t.priceYearly : t.priceMonthly;
            return (
              <motion.div
                key={t.name}
                initial={{ opacity: 0, y: 12 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true, margin: "-60px" }}
                transition={{ duration: 0.4, delay: i * 0.05 }}
                className={cn(
                  "relative rounded-xl border bg-card p-7 shadow-elev-1",
                  t.highlight
                    ? "border-primary/50 shadow-elev-3 ring-1 ring-primary/30"
                    : "border-border",
                )}
              >
                {t.highlight && (
                  <span className="absolute -top-2.5 left-7 rounded-full bg-primary px-2.5 py-0.5 text-2xs font-medium uppercase tracking-wider text-primary-foreground">
                    Recommended
                  </span>
                )}
                <h3 className="text-base font-semibold tracking-tight">{t.name}</h3>
                <p className="mt-1 text-sm text-muted-foreground">{t.description}</p>
                <div className="mt-6 flex items-baseline gap-1">
                  <span className="text-4xl font-semibold tracking-tight">${price}</span>
                  <span className="text-sm text-muted-foreground">/{yearly ? "mo, billed yearly" : "month"}</span>
                </div>
                <Button
                  asChild
                  size="lg"
                  variant={t.highlight ? "primary" : "outline"}
                  className="mt-7 w-full"
                >
                  <Link href="/login">{t.cta}</Link>
                </Button>
                <ul className="mt-7 space-y-3">
                  {t.features.map((f) => (
                    <li key={f} className="flex items-start gap-2.5 text-sm">
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                      <span>{f}</span>
                    </li>
                  ))}
                </ul>
              </motion.div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
