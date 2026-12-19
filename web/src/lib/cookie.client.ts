// Client-side cookie utilities.
// These functions manage cookies in the browser only.
// Server actions handle cookie updates on the server side.

function writeClientCookie(serializedCookie: string) {
  // biome-ignore lint/suspicious/noDocumentCookie: This project still uses document.cookie for broad browser support.
  document.cookie = serializedCookie;
}

export function setClientCookie(key: string, value: string, days = 7) {
  const expires = new Date(Date.now() + days * 864e5).toUTCString();
  writeClientCookie(`${key}=${value}; expires=${expires}; path=/`);
}

export function getClientCookie(key: string) {
  return document.cookie
    .split("; ")
    .find((row) => row.startsWith(`${key}=`))
    ?.split("=")[1];
}

export function readSidebarPreferences() {
  const prefs = new Map<string, string>();
  if (typeof document === "undefined") return prefs;
  let raw: string;
  try {
    raw = document.cookie;
  } catch {
    return prefs;
  }
  for (const field of raw.split(";")) {
    const pos = field.indexOf("=");
    if (pos < 1) continue;
    const key = field.slice(0, pos).trim();
    if (key !== "sidebar_state" && key !== "sidebar_variant" && key !== "sidebar_collapsible") continue;
    if (!prefs.has(key)) prefs.set(key, field.slice(pos + 1));
    if (prefs.size === 3) break;
  }
  return prefs;
}

export function deleteClientCookie(key: string) {
  writeClientCookie(`${key}=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/`);
}
