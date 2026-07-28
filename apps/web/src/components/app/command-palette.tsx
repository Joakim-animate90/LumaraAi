"use client";
import * as React from "react";
import { useRouter } from "next/navigation";
import {
  FileText,
  Linkedin,
  MessagesSquare,
  Home,
  CreditCard,
  Settings,
  User2,
  Sun,
  Moon,
  Monitor,
  Plus,
  Target,
} from "lucide-react";
import { useTheme } from "next-themes";
import { toast } from "sonner";
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from "@/components/ui/command";
import { useCreateResume } from "@/lib/api/hooks";

export function CommandPalette({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const router = useRouter();
  const { setTheme } = useTheme();
  const create = useCreateResume();
  const go = (href: string) => () => {
    onOpenChange(false);
    router.push(href);
  };

  async function newResume() {
    onOpenChange(false);
    try {
      const r = await create.mutateAsync({ title: "Untitled resume" });
      router.push(`/resumes/${r.id}`);
    } catch (e: any) {
      toast.error(e.message ?? "Could not create resume");
    }
  }

  return (
    <CommandDialog open={open} onOpenChange={onOpenChange}>
      <CommandInput placeholder="Search anywhere…" />
      <CommandList>
        <CommandEmpty>No results.</CommandEmpty>
        <CommandGroup heading="Quick actions">
          <CommandItem onSelect={newResume}>
            <Plus /> New resume
          </CommandItem>
        </CommandGroup>
        <CommandSeparator />
        <CommandGroup heading="Navigate">
          <CommandItem onSelect={go("/dashboard")}><Home /> Overview</CommandItem>
          <CommandItem onSelect={go("/resumes")}><FileText /> Resumes</CommandItem>
          <CommandItem onSelect={go("/tailor")}><Target /> Tailor to a job</CommandItem>
          <CommandItem onSelect={go("/linkedin")}><Linkedin /> LinkedIn</CommandItem>
          <CommandItem onSelect={go("/interview")}><MessagesSquare /> Interview</CommandItem>
          <CommandItem onSelect={go("/billing")}><CreditCard /> Billing</CommandItem>
          <CommandItem onSelect={go("/settings")}><Settings /> Settings</CommandItem>
          <CommandItem onSelect={go("/profile")}><User2 /> Profile</CommandItem>
        </CommandGroup>
        <CommandSeparator />
        <CommandGroup heading="Theme">
          <CommandItem onSelect={() => { setTheme("light"); onOpenChange(false); }}><Sun /> Light</CommandItem>
          <CommandItem onSelect={() => { setTheme("dark"); onOpenChange(false); }}><Moon /> Dark</CommandItem>
          <CommandItem onSelect={() => { setTheme("system"); onOpenChange(false); }}><Monitor /> System</CommandItem>
        </CommandGroup>
      </CommandList>
    </CommandDialog>
  );
}
