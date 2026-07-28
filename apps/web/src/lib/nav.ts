import {
  Home,
  FileText,
  Linkedin,
  MessagesSquare,
  CreditCard,
  Settings,
  Target,
  User2,
  type LucideIcon,
} from "lucide-react";

export type NavItem = {
  href: string;
  label: string;
  icon: LucideIcon;
  group?: "main" | "account";
};

export const NAV: NavItem[] = [
  { href: "/dashboard", label: "Overview", icon: Home, group: "main" },
  { href: "/resumes", label: "Resumes", icon: FileText, group: "main" },
  { href: "/tailor", label: "Tailor to a job", icon: Target, group: "main" },
  { href: "/linkedin", label: "LinkedIn", icon: Linkedin, group: "main" },
  { href: "/interview", label: "Interview", icon: MessagesSquare, group: "main" },
  { href: "/billing", label: "Billing", icon: CreditCard, group: "account" },
  { href: "/settings", label: "Settings", icon: Settings, group: "account" },
  { href: "/profile", label: "Profile", icon: User2, group: "account" },
];
