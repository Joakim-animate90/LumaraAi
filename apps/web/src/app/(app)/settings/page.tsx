"use client";
import * as React from "react";
import { useRouter } from "next/navigation";
import { useTheme } from "next-themes";
import { toast } from "sonner";
import { PageHeader, PageShell } from "@/components/app/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Separator } from "@/components/ui/separator";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { useDeleteAccount } from "@/lib/api/hooks";
import { setAccessToken } from "@/lib/api/client";
import { applyDensity, readPref, writePref, type Density } from "@/lib/prefs";

export default function SettingsPage() {
  const { theme, setTheme } = useTheme();
  const router = useRouter();
  const deleteAccount = useDeleteAccount();

  const [density, setDensity] = React.useState<Density>("comfortable");
  const [emailUpdates, setEmailUpdates] = React.useState(true);
  const [productNews, setProductNews] = React.useState(false);

  // Hydrate persisted preferences on mount.
  React.useEffect(() => {
    setDensity(readPref<Density>("density", "comfortable"));
    setEmailUpdates(readPref("email_updates", true));
    setProductNews(readPref("product_news", false));
  }, []);

  function changeDensity(d: Density) {
    setDensity(d);
    writePref("density", d);
    applyDensity(d);
  }

  async function onDeleteAccount() {
    try {
      await deleteAccount.mutateAsync();
      setAccessToken(null);
      toast.success("Your account has been deleted");
      router.push("/");
    } catch (e: any) {
      toast.error(e.message ?? "Could not delete account");
    }
  }

  return (
    <PageShell>
      <PageHeader title="Settings" description="Tune Lumara to your preferences." />

      <div className="mt-8 space-y-6">
        <Card>
          <CardHeader>
            <CardTitle>Appearance</CardTitle>
            <CardDescription>Choose how Lumara looks to you.</CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label>Theme</Label>
              <Select value={theme} onValueChange={setTheme}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="system">System</SelectItem>
                  <SelectItem value="light">Light</SelectItem>
                  <SelectItem value="dark">Dark</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label>Density</Label>
              <Select value={density} onValueChange={(v) => changeDensity(v as Density)}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="comfortable">Comfortable</SelectItem>
                  <SelectItem value="compact">Compact</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Notifications</CardTitle>
            <CardDescription>What lands in your inbox.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-5">
            <NotificationRow
              title="Job completion emails"
              description="Get an email when an AI job finishes."
              checked={emailUpdates}
              onChange={(v) => {
                setEmailUpdates(v);
                writePref("email_updates", v);
              }}
            />
            <Separator />
            <NotificationRow
              title="Product news"
              description="Occasional updates about new features. Roughly once a month."
              checked={productNews}
              onChange={(v) => {
                setProductNews(v);
                writePref("product_news", v);
              }}
            />
          </CardContent>
        </Card>

        <Card className="border-destructive/30">
          <CardHeader>
            <CardTitle className="text-destructive">Danger zone</CardTitle>
            <CardDescription>Irreversible actions on your data.</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="flex items-center justify-between gap-4 rounded-lg border border-border bg-background p-4">
              <div>
                <p className="text-sm font-medium">Delete account</p>
                <p className="mt-0.5 text-2xs text-muted-foreground">
                  Permanently removes your account, resumes, and AI history.
                </p>
              </div>
              <Dialog>
                <DialogTrigger asChild>
                  <Button variant="destructive">Delete account</Button>
                </DialogTrigger>
                <DialogContent>
                  <DialogHeader>
                    <DialogTitle>Delete your account?</DialogTitle>
                    <DialogDescription>
                      This is permanent. Resumes, AI history, and subscriptions will be removed,
                      and you will be signed out everywhere.
                    </DialogDescription>
                  </DialogHeader>
                  <DialogFooter>
                    <DialogClose asChild>
                      <Button variant="outline">Cancel</Button>
                    </DialogClose>
                    <Button
                      variant="destructive"
                      loading={deleteAccount.isPending}
                      onClick={onDeleteAccount}
                    >
                      Yes, delete everything
                    </Button>
                  </DialogFooter>
                </DialogContent>
              </Dialog>
            </div>
          </CardContent>
        </Card>
      </div>
    </PageShell>
  );
}

function NotificationRow({
  title,
  description,
  checked,
  onChange,
}: {
  title: string;
  description: string;
  checked: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-4">
      <div>
        <p className="text-sm font-medium">{title}</p>
        <p className="text-xs text-muted-foreground">{description}</p>
      </div>
      <Switch checked={checked} onCheckedChange={onChange} />
    </div>
  );
}
