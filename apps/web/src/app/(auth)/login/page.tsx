"use client";
import * as React from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { motion } from "framer-motion";
import { ArrowLeft, ShieldCheck } from "lucide-react";
import { Logo } from "@/components/shared/logo";
import { GoogleIcon, GitHubIcon, LinkedInIcon } from "@/components/shared/provider-icons";
import { Button } from "@/components/ui/button";
import { oauthStartURL } from "@/lib/api/client";
import { Suspense } from "react";

function LoginInner() {
  const sp = useSearchParams();
  const err = sp.get("error");
  return (
    <div className="grid min-h-screen lg:grid-cols-2">
      {/* Left: form */}
      <div className="flex flex-col px-6 py-8 lg:px-12">
        <div className="flex items-center justify-between">
          <Logo />
          <Link
            href="/"
            className="inline-flex items-center gap-1 text-sm text-muted-foreground transition-colors hover:text-foreground"
          >
            <ArrowLeft className="h-4 w-4" />
            Back to site
          </Link>
        </div>

        <div className="flex flex-1 items-center">
          <motion.div
            initial={{ opacity: 0, y: 10 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.4 }}
            className="mx-auto w-full max-w-sm"
          >
            <h1 className="text-2xl font-semibold tracking-tight">Welcome back.</h1>
            <p className="mt-1.5 text-sm text-muted-foreground">
              Sign in to continue to LumaraAI. New here? You'll be set up automatically.
            </p>

            {err && (
              <div className="mt-5 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                Something went wrong: {err}. Please try again.
              </div>
            )}

            <div className="mt-7 grid gap-2.5">
              <Button asChild variant="outline" size="lg" className="justify-center">
                <a href={oauthStartURL("google")}>
                  <GoogleIcon className="h-4 w-4" />
                  Continue with Google
                </a>
              </Button>
              <Button asChild variant="outline" size="lg" className="justify-center">
                <a href={oauthStartURL("github")}>
                  <GitHubIcon className="h-4 w-4" />
                  Continue with GitHub
                </a>
              </Button>
              <Button asChild variant="outline" size="lg" className="justify-center">
                <a href={oauthStartURL("linkedin")}>
                  <LinkedInIcon className="h-4 w-4" />
                  Continue with LinkedIn
                </a>
              </Button>
            </div>

            <p className="mt-7 flex items-center gap-1.5 text-2xs text-muted-foreground">
              <ShieldCheck className="h-3.5 w-3.5" />
              OAuth only — we never store passwords.
            </p>

            <p className="mt-6 text-2xs text-muted-foreground">
              By continuing you agree to our{" "}
              <Link href="/terms" className="text-foreground underline-offset-4 hover:underline">
                Terms
              </Link>{" "}
              and{" "}
              <Link href="/privacy" className="text-foreground underline-offset-4 hover:underline">
                Privacy
              </Link>
              .
            </p>
          </motion.div>
        </div>

        <p className="text-2xs text-muted-foreground">© {new Date().getFullYear()} LumaraAI</p>
      </div>

      {/* Right: visual */}
      <aside className="relative hidden overflow-hidden border-l border-border bg-card lg:flex lg:flex-col">
        <div className="absolute inset-0 bg-grid mask-radial opacity-50" />
        <div className="absolute inset-x-0 top-0 h-80 bg-[radial-gradient(closest-side_at_50%_0%,hsl(var(--primary)/0.18),transparent)]" />
        <div className="relative z-10 flex flex-1 items-center justify-center px-16">
          <div className="max-w-md">
            <blockquote className="text-2xl font-medium leading-snug tracking-tight">
              "Lumara rewrote my resume on a Monday. I had three onsites by Friday."
            </blockquote>
            <div className="mt-6 flex items-center gap-3">
              <div className="h-9 w-9 rounded-full bg-gradient-to-br from-primary/30 to-primary/5 ring-1 ring-primary/30" />
              <div>
                <div className="text-sm font-medium">Priya M.</div>
                <div className="text-2xs text-muted-foreground">Senior Software Engineer</div>
              </div>
            </div>
          </div>
        </div>
      </aside>
    </div>
  );
}

export default function LoginPage() {
  return (
    <Suspense>
      <LoginInner />
    </Suspense>
  );
}
