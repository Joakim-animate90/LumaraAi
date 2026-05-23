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
} from "lucide-react";
import { useTheme } from "next-themes";
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
  CommandShortcut,
} from "@/components/ui/command";

export function CommandPalette({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const router = useRouter();
  const { setTheme } = useTheme();
  const go = (href: string) => () => {
    onOpenChange(false);
    router.push(href);
  };

  return (
    <CommandDialog open={open} onOpenChange={onOpenChange}>
      <CommandInput placeholder="Search anywhere…" />
      <CommandList>
        <CommandEmpty>No results.</CommandEmpty>
        <CommandGroup heading="Quick actions">
          <CommandItem onSelect={go("/resumes/new")}>
            <Plus /> New resume <CommandShortcut>⌘N</CommandShortcut>
          </CommandItem>
        </CommandGroup>
        <CommandSeparator />
        <CommandGroup heading="Navigate">
          <CommandItem onSelect={go("/dashboard")}><Home /> Overview</CommandItem>
          <CommandItem onSelect={go("/resumes")}><FileText /> Resumes</CommandItem>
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
