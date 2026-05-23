import Link from "next/link";
import { cn } from "@/lib/utils";

export function LogoMark({ className }: { className?: string }) {
  // Restrained mark — a thin square frame with an offset accent square.
  return (
    <svg
      viewBox="0 0 24 24"
      className={cn("h-5 w-5 text-foreground", className)}
      aria-hidden
    >
      <rect
        x="3"
        y="3"
        width="14"
        height="14"
        rx="3"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
      />
      <rect x="9" y="9" width="12" height="12" rx="3" fill="hsl(var(--primary))" />
    </svg>
  );
}

export function Logo({
  href = "/",
  className,
  showWordmark = true,
}: {
  href?: string;
  className?: string;
  showWordmark?: boolean;
}) {
  return (
    <Link href={href} className={cn("inline-flex items-center gap-2", className)}>
      <LogoMark />
      {showWordmark && (
        <span className="text-[15px] font-semibold tracking-tight text-foreground">
          Lumara<span className="text-muted-foreground">AI</span>
        </span>
      )}
    </Link>
  );
}
