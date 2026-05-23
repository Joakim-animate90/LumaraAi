"use client";
import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { setAccessToken, getAccessToken } from "@/lib/api/client";

// Reads the access token from the OAuth callback URL fragment, persists it,
// strips the hash, and redirects unauthenticated visitors to /login.
export function AuthBootstrap() {
  const router = useRouter();
  useEffect(() => {
    if (typeof window === "undefined") return;
    const hash = window.location.hash;
    if (hash.startsWith("#access_token=")) {
      setAccessToken(hash.replace("#access_token=", ""));
      window.history.replaceState({}, "", window.location.pathname + window.location.search);
    }
    if (!getAccessToken()) {
      router.replace(`/login?return_to=${encodeURIComponent(window.location.pathname)}`);
    }
  }, [router]);
  return null;
}
