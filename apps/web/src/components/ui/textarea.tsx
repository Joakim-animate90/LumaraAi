"use client";
import * as React from "react";
import { cn } from "@/lib/utils";

export interface TextareaProps extends React.TextareaHTMLAttributes<HTMLTextAreaElement> {
  autoGrow?: boolean;
}

export const Textarea = React.forwardRef<HTMLTextAreaElement, TextareaProps>(
  ({ className, autoGrow, onChange, ...props }, ref) => {
    const localRef = React.useRef<HTMLTextAreaElement | null>(null);
    React.useImperativeHandle(ref, () => localRef.current as HTMLTextAreaElement);

    React.useEffect(() => {
      if (!autoGrow || !localRef.current) return;
      const el = localRef.current;
      el.style.height = "auto";
      el.style.height = `${el.scrollHeight}px`;
    });

    return (
      <textarea
        ref={localRef}
        onChange={(e) => {
          if (autoGrow) {
            e.currentTarget.style.height = "auto";
            e.currentTarget.style.height = `${e.currentTarget.scrollHeight}px`;
          }
          onChange?.(e);
        }}
        className={cn(
          "flex min-h-[80px] w-full rounded-md border border-input bg-background px-3 py-2 text-sm",
          "shadow-sm transition-colors placeholder:text-muted-foreground",
          "focus-visible:outline-none focus-visible:border-primary focus-visible:ring-2 focus-visible:ring-ring/30",
          "disabled:cursor-not-allowed disabled:opacity-50 resize-y",
          autoGrow && "resize-none overflow-hidden",
          className,
        )}
        {...props}
      />
    );
  },
);
Textarea.displayName = "Textarea";
