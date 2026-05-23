import Link from "next/link";
import { Logo } from "@/components/shared/logo";

const COLS = [
  {
    label: "Product",
    links: [
      { href: "#features", label: "Features" },
      { href: "#pricing", label: "Pricing" },
      { href: "/login", label: "Sign in" },
    ],
  },
  {
    label: "Company",
    links: [
      { href: "#", label: "About" },
      { href: "#", label: "Careers" },
      { href: "#", label: "Contact" },
    ],
  },
  {
    label: "Legal",
    links: [
      { href: "/privacy", label: "Privacy" },
      { href: "/terms", label: "Terms" },
      { href: "/security", label: "Security" },
    ],
  },
];

export function SiteFooter() {
  return (
    <footer className="border-t border-border bg-background">
      <div className="container py-14">
        <div className="grid gap-10 md:grid-cols-[1.5fr_repeat(3,1fr)]">
          <div className="max-w-sm">
            <Logo />
            <p className="mt-4 text-sm text-muted-foreground">
              Clarity for your career. Powered by AI. Trusted by professionals at
              fast-moving companies worldwide.
            </p>
          </div>
          {COLS.map((c) => (
            <div key={c.label}>
              <h3 className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
                {c.label}
              </h3>
              <ul className="mt-4 space-y-3">
                {c.links.map((l) => (
                  <li key={l.label}>
                    <Link
                      href={l.href}
                      className="text-sm text-foreground/80 transition-colors hover:text-foreground"
                    >
                      {l.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
        <div className="mt-12 flex flex-col items-start justify-between gap-3 border-t border-border pt-6 text-sm text-muted-foreground sm:flex-row sm:items-center">
          <p>© {new Date().getFullYear()} LumaraAI, Inc. All rights reserved.</p>
          <p className="text-xs">Built for people who want the next role.</p>
        </div>
      </div>
    </footer>
  );
}
