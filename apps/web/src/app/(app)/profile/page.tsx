"use client";
import * as React from "react";
import { CheckCircle2 } from "lucide-react";
import { toast } from "sonner";
import { PageHeader, PageShell } from "@/components/app/page-header";
import { useLinkedAccounts, useMe, useUpdateMe } from "@/lib/api/hooks";
import { oauthStartURL } from "@/lib/api/client";
import type { OAuthProvider } from "@/lib/api/types";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Label } from "@/components/ui/label";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Button } from "@/components/ui/button";
import { GoogleIcon, GitHubIcon, LinkedInIcon } from "@/components/shared/provider-icons";
import { initials, formatDate } from "@/lib/utils";

const PROVIDERS: { id: OAuthProvider; label: string; icon: React.ReactNode }[] = [
  { id: "google", label: "Google", icon: <GoogleIcon className="h-4 w-4" /> },
  { id: "github", label: "GitHub", icon: <GitHubIcon className="h-4 w-4" /> },
  { id: "linkedin", label: "LinkedIn", icon: <LinkedInIcon className="h-4 w-4" /> },
];

export default function ProfilePage() {
  const { data: user, isLoading } = useMe();
  const updateMe = useUpdateMe();

  const [name, setName] = React.useState("");
  React.useEffect(() => {
    if (user) setName(user.display_name);
  }, [user]);

  const nameChanged = !!user && name.trim() !== user.display_name && name.trim().length > 0;

  async function saveName() {
    try {
      await updateMe.mutateAsync({ display_name: name.trim() });
      toast.success("Profile updated");
    } catch (e: any) {
      toast.error(e.message ?? "Could not update profile");
    }
  }

  return (
    <PageShell>
      <PageHeader title="Profile" description="How you appear inside Lumara." />

      <Card className="mt-7">
        <CardContent className="flex flex-col items-start gap-5 p-6 sm:flex-row sm:items-center">
          {isLoading ? (
            <>
              <Skeleton className="h-16 w-16 rounded-full" />
              <div className="space-y-2">
                <Skeleton className="h-4 w-44" />
                <Skeleton className="h-3 w-32" />
              </div>
            </>
          ) : (
            <>
              <Avatar className="h-16 w-16 ring-4 ring-background ring-offset-2 ring-offset-border">
                <AvatarImage src={user?.avatar_url} alt={user?.display_name} />
                <AvatarFallback>{initials(user?.display_name)}</AvatarFallback>
              </Avatar>
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <h2 className="truncate text-lg font-semibold tracking-tight">
                    {user?.display_name}
                  </h2>
                  <Badge variant={user?.plan === "free" ? "default" : "primary"}>
                    {user?.plan?.toUpperCase()}
                  </Badge>
                </div>
                <p className="truncate text-sm text-muted-foreground">{user?.email}</p>
                <p className="mt-1 text-2xs text-muted-foreground">
                  Member since {user ? formatDate(user.created_at) : "—"}
                </p>
              </div>
            </>
          )}
        </CardContent>
      </Card>

      <div className="mt-6 grid gap-5 md:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Account details</CardTitle>
            <CardDescription>Your display name is shown across Lumara.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="display_name">Display name</Label>
              <Input
                id="display_name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={120}
                placeholder="Your name"
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="email">Email</Label>
              <Input id="email" value={user?.email ?? ""} disabled readOnly />
              <p className="text-2xs text-muted-foreground">
                Managed by your sign-in provider.
              </p>
            </div>
            <Button onClick={saveName} disabled={!nameChanged} loading={updateMe.isPending}>
              Save changes
            </Button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Connected accounts</CardTitle>
            <CardDescription>OAuth providers linked to this account.</CardDescription>
          </CardHeader>
          <CardContent>
            <ConnectedAccounts />
          </CardContent>
        </Card>
      </div>
    </PageShell>
  );
}

function ConnectedAccounts() {
  const { data: linked, isLoading } = useLinkedAccounts();
  const [returnTo, setReturnTo] = React.useState<string>();
  React.useEffect(() => {
    setReturnTo(`${window.location.origin}/profile`);
  }, []);

  if (isLoading) {
    return (
      <div className="space-y-2">
        {Array.from({ length: 3 }).map((_, i) => (
          <Skeleton key={i} className="h-12 w-full rounded-md" />
        ))}
      </div>
    );
  }

  return (
    <ul className="divide-y divide-border rounded-md border border-border">
      {PROVIDERS.map((p) => {
        const account = linked?.find((a) => a.provider === p.id);
        return (
          <li key={p.id} className="flex items-center justify-between gap-3 px-4 py-3">
            <div className="flex min-w-0 items-center gap-3">
              <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-md border border-border bg-background">
                {p.icon}
              </span>
              <div className="min-w-0">
                <p className="text-sm font-medium">{p.label}</p>
                <p className="truncate text-2xs text-muted-foreground">
                  {account ? account.email || "Connected" : "Not connected"}
                </p>
              </div>
            </div>
            {account ? (
              <span className="inline-flex items-center gap-1.5 text-2xs font-medium text-success">
                <CheckCircle2 className="h-3.5 w-3.5" />
                Connected
              </span>
            ) : (
              <Button asChild variant="outline" size="sm">
                <a href={oauthStartURL(p.id, returnTo)}>Connect</a>
              </Button>
            )}
          </li>
        );
      })}
    </ul>
  );
}
