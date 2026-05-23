"use client";
import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { NAV, type NavItem } from "@/lib/nav";
import { Logo } from "@/components/shared/logo";
import { cn } from "@/lib/utils";
import { useMe } from "@/lib/api/hooks";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { initials } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { ChevronsUpDown, LogOut, CreditCard, Settings } from "lucide-react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { apiFetch, setAccessToken } from "@/lib/api/client";
import { useRouter } from "next/navigation";

export function Sidebar() {
  return (
    <aside className="hidden h-screen w-60 shrink-0 flex-col border-r border-border bg-card/40 lg:flex">
      <div className="flex h-14 items-center px-5">
        <Logo />
      </div>
      <NavList />
      <UserMenu />
    </aside>
  );
}

export function MobileNav({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <div className="flex h-full flex-col">
      <div className="flex h-14 items-center px-5">
        <Logo />
      </div>
      <NavList onNavigate={onNavigate} />
      <UserMenu />
    </div>
  );
}

function NavList({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();
  const main = NAV.filter((n) => n.group === "main");
  const account = NAV.filter((n) => n.group === "account");

  return (
    <nav className="flex flex-1 flex-col gap-6 overflow-y-auto p-3">
      <NavGroup title="Workspace">
        {main.map((n) => (
          <NavLink key={n.href} item={n} active={isActive(pathname, n.href)} onNavigate={onNavigate} />
        ))}
      </NavGroup>
      <NavGroup title="Account">
        {account.map((n) => (
          <NavLink key={n.href} item={n} active={isActive(pathname, n.href)} onNavigate={onNavigate} />
        ))}
      </NavGroup>
    </nav>
  );
}

function NavGroup({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div>
      <p className="px-3 pb-1.5 text-2xs font-medium uppercase tracking-wider text-muted-foreground">
        {title}
      </p>
      <div className="flex flex-col gap-0.5">{children}</div>
    </div>
  );
}

function NavLink({
  item,
  active,
  onNavigate,
}: {
  item: NavItem;
  active: boolean;
  onNavigate?: () => void;
}) {
  return (
    <Link
      href={item.href}
      onClick={onNavigate}
      className={cn(
        "group flex items-center gap-2.5 rounded-md px-3 py-1.5 text-sm transition-colors",
        active
          ? "bg-accent text-foreground"
          : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
      )}
    >
      <item.icon
        className={cn(
          "h-4 w-4 shrink-0 transition-colors",
          active ? "text-foreground" : "text-muted-foreground group-hover:text-foreground",
        )}
      />
      {item.label}
    </Link>
  );
}

function UserMenu() {
  const { data: user } = useMe();
  const router = useRouter();

  async function logout() {
    await apiFetch<void>("/v1/auth/logout", { method: "POST", auth: false }).catch(() => {});
    setAccessToken(null);
    router.push("/login");
  }

  return (
    <div className="border-t border-border p-3">
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button className="flex w-full items-center gap-3 rounded-md px-2 py-2 text-left transition-colors hover:bg-accent">
            <Avatar className="h-8 w-8">
              <AvatarImage src={user?.avatar_url} alt={user?.display_name} />
              <AvatarFallback>{initials(user?.display_name)}</AvatarFallback>
            </Avatar>
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-medium">{user?.display_name ?? "—"}</div>
              <div className="flex items-center gap-1.5">
                <span className="truncate text-2xs text-muted-foreground">{user?.email}</span>
              </div>
            </div>
            <ChevronsUpDown className="h-4 w-4 text-muted-foreground" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-56">
          <DropdownMenuLabel>
            <div className="text-2xs font-normal text-muted-foreground">Signed in as</div>
            <div className="truncate text-sm font-medium text-foreground">{user?.email}</div>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuItem asChild>
            <Link href="/billing"><CreditCard /> Billing</Link>
          </DropdownMenuItem>
          <DropdownMenuItem asChild>
            <Link href="/settings"><Settings /> Settings</Link>
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={logout}><LogOut /> Sign out</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {user && (
        <div className="mt-2 flex items-center justify-between px-2">
          <span className="text-2xs text-muted-foreground">Plan</span>
          <Badge variant={user.plan === "free" ? "default" : "primary"}>
            {user.plan.toUpperCase()}
          </Badge>
        </div>
      )}
    </div>
  );
}

function isActive(pathname: string | null, href: string) {
  if (!pathname) return false;
  if (href === "/dashboard") return pathname === "/dashboard";
  return pathname === href || pathname.startsWith(href + "/");
}
