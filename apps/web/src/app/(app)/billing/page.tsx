"use client";
import * as React from "react";
import { Check, CreditCard } from "lucide-react";
import { toast } from "sonner";
import { PageHeader, PageShell } from "@/components/app/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import { useCheckout, useMe } from "@/lib/api/hooks";
import { cn } from "@/lib/utils";

const TIERS = [
  {
    id: "free" as const,
    name: "Free",
    description: "Try the engines.",
    priceMonthly: 0,
    priceYearly: 0,
    features: [
      "3 resume optimizations / month",
      "1 LinkedIn polish",
      "1 interview prep set",
      "ATS score",
    ],
  },
  {
    id: "pro" as const,
    name: "Pro",
    description: "For active job-seekers.",
    priceMonthly: 19,
    priceYearly: 15,
    features: [
      "100 resume optimizations / month",
      "20 LinkedIn polishes / month",
      "20 interview prep sets",
      "Priority queue",
    ],
    recommended: true,
  },
  {
    id: "premium" as const,
    name: "Premium",
    description: "For senior roles & power users.",
    priceMonthly: 49,
    priceYearly: 39,
    features: [
      "Unlimited everything",
      "Claude Opus & GPT-4o",
      "Concierge interview drills",
      "1-on-1 review credits",
    ],
  },
];

export default function BillingPage() {
  const { data: user } = useMe();
  const checkout = useCheckout();
  const [yearly, setYearly] = React.useState(true);

  async function upgrade(plan: "pro" | "premium") {
    try {
      await checkout.mutateAsync(plan);
    } catch (e: any) {
      toast.error(e.message ?? "Could not start checkout");
    }
  }

  const currentPlan = user?.plan ?? "free";

  return (
    <PageShell>
      <PageHeader
        title="Billing"
        description="Manage your plan and review invoices."
      />

      <Card className="mt-7">
        <CardHeader className="flex-row items-start justify-between">
          <div>
            <CardTitle className="flex items-center gap-2">
              <CreditCard className="h-4 w-4" /> Current plan
            </CardTitle>
            <CardDescription>You're on the {currentPlan.toUpperCase()} plan.</CardDescription>
          </div>
          <Badge variant={currentPlan === "free" ? "default" : "primary"}>
            {currentPlan.toUpperCase()}
          </Badge>
        </CardHeader>
      </Card>

      <div className="mt-8 flex items-center justify-between">
        <div>
          <h2 className="text-base font-semibold tracking-tight">Plans</h2>
          <p className="text-sm text-muted-foreground">Upgrade any time — prorated automatically.</p>
        </div>
        <div className="inline-flex items-center gap-3 rounded-full border border-border bg-card px-3 py-1.5 text-sm">
          <span className={cn(!yearly && "font-medium text-foreground", yearly && "text-muted-foreground")}>Monthly</span>
          <Switch checked={yearly} onCheckedChange={setYearly} aria-label="Toggle yearly" />
          <span className={cn(yearly && "font-medium text-foreground", !yearly && "text-muted-foreground")}>
            Yearly
            <span className="ml-1.5 rounded-full bg-success/15 px-1.5 py-0.5 text-2xs font-medium text-success">
              -20%
            </span>
          </span>
        </div>
      </div>

      <div className="mt-5 grid gap-5 lg:grid-cols-3">
        {TIERS.map((t) => {
          const price = yearly ? t.priceYearly : t.priceMonthly;
          const isCurrent = t.id === currentPlan;
          return (
            <Card
              key={t.id}
              className={cn(
                "relative p-7",
                t.recommended && "border-primary/50 ring-1 ring-primary/30 shadow-elev-2",
              )}
            >
              {t.recommended && (
                <span className="absolute -top-2.5 left-7 rounded-full bg-primary px-2.5 py-0.5 text-2xs font-medium uppercase tracking-wider text-primary-foreground">
                  Recommended
                </span>
              )}
              <h3 className="text-base font-semibold tracking-tight">{t.name}</h3>
              <p className="mt-1 text-sm text-muted-foreground">{t.description}</p>
              <div className="mt-5 flex items-baseline gap-1">
                <span className="text-4xl font-semibold tracking-tight">${price}</span>
                <span className="text-sm text-muted-foreground">
                  /{yearly ? "mo, yearly" : "month"}
                </span>
              </div>
              <Button
                size="lg"
                className="mt-6 w-full"
                variant={t.recommended ? "primary" : "outline"}
                disabled={isCurrent || t.id === "free"}
                loading={checkout.isPending && (checkout.variables as any) === t.id}
                onClick={() => t.id !== "free" && upgrade(t.id)}
              >
                {isCurrent ? "Current plan" : t.id === "free" ? "Free forever" : `Upgrade to ${t.name}`}
              </Button>
              <ul className="mt-6 space-y-2.5">
                {t.features.map((f) => (
                  <li key={f} className="flex items-start gap-2 text-sm">
                    <Check className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                    <span>{f}</span>
                  </li>
                ))}
              </ul>
            </Card>
          );
        })}
      </div>

      <Card className="mt-8">
        <CardHeader>
          <CardTitle>Invoices</CardTitle>
          <CardDescription>Payment history shows up here once you upgrade.</CardDescription>
        </CardHeader>
        <CardContent>
          <p className="text-sm text-muted-foreground">No invoices yet.</p>
        </CardContent>
      </Card>
    </PageShell>
  );
}
