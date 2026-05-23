"use client";
import { PageHeader, PageShell } from "@/components/app/page-header";
import { useMe } from "@/lib/api/hooks";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Label } from "@/components/ui/label";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Button } from "@/components/ui/button";
import { initials, formatDate } from "@/lib/utils";

export default function ProfilePage() {
  const { data: user, isLoading } = useMe();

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
            <CardDescription>Synced from your OAuth provider.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-1.5">
              <Label>Display name</Label>
              <Input defaultValue={user?.display_name ?? ""} />
            </div>
            <div className="space-y-1.5">
              <Label>Email</Label>
              <Input defaultValue={user?.email ?? ""} disabled />
              <p className="text-2xs text-muted-foreground">
                Managed by your sign-in provider.
              </p>
            </div>
            <Button>Save changes</Button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Connected accounts</CardTitle>
            <CardDescription>OAuth providers linked to this account.</CardDescription>
          </CardHeader>
          <CardContent>
            <ul className="divide-y divide-border rounded-md border border-border">
              {[
                { provider: "Google", connected: true },
                { provider: "GitHub", connected: false },
                { provider: "LinkedIn", connected: false },
              ].map((p) => (
                <li key={p.provider} className="flex items-center justify-between gap-3 px-4 py-3">
                  <div>
                    <p className="text-sm font-medium">{p.provider}</p>
                    <p className="text-2xs text-muted-foreground">
                      {p.connected ? "Connected" : "Not connected"}
                    </p>
                  </div>
                  <Button variant="outline" size="sm">
                    {p.connected ? "Disconnect" : "Connect"}
                  </Button>
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      </div>
    </PageShell>
  );
}
