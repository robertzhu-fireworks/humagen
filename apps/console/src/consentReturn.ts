// A consent's return leaves the address first and is held for Connections, once.
const path = "/connections/callback";
type ConsentReturn = { params: URLSearchParams } | { googleSignInFailed: true };
let held: ConsentReturn | null = null;

export function takeConsentReturn(w: Window = window): void {
  const q = new URLSearchParams(w.location.search);
  if (w.location.pathname === "/settings/plugins" && q.get("connection_signin") === "google") {
    held = { googleSignInFailed: true };
    w.history.replaceState(w.history.state, "", "/settings/plugins");
    return;
  }
  if (w.location.pathname !== path) return;
  if (q.has("state") || q.has("code")) held = { params: q };
  w.history.replaceState(w.history.state, "", "/connections");
}

export function consentReturn(): ConsentReturn | null {
  if (!held) takeConsentReturn();
  const out = held;
  held = null;
  return out;
}

/** Sign-in comes back to this page; to the callback page, with nothing of its return. */
export const signInAddress = ({ pathname, search }: Pick<Location, "pathname" | "search">) =>
  `/auth/login?return_to=${encodeURIComponent(pathname === path ? path : pathname + search)}`;
