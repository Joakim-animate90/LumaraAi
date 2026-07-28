// Client-side preferences persisted to localStorage. These are UI-only
// settings (density, notification opt-ins) that have no server counterpart.

export type Density = "comfortable" | "compact";

const PREFIX = "lumara_pref_";

export function readPref<T>(key: string, fallback: T): T {
  if (typeof window === "undefined") return fallback;
  try {
    const raw = window.localStorage.getItem(PREFIX + key);
    return raw === null ? fallback : (JSON.parse(raw) as T);
  } catch {
    return fallback;
  }
}

export function writePref<T>(key: string, value: T) {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(PREFIX + key, JSON.stringify(value));
  } catch {
    /* storage full or blocked — preference just won't stick */
  }
}

// Density is applied as a data attribute on <html>; globals.css scales the
// root font size so the whole rem-based layout tightens up.
export function applyDensity(d: Density) {
  if (typeof document === "undefined") return;
  document.documentElement.dataset.density = d;
}

export function initDensity() {
  applyDensity(readPref<Density>("density", "comfortable"));
}
