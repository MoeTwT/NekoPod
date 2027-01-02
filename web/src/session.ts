type DSMWindow = Window & {
  SYNO?: { SDS?: { Session?: { SynoToken?: unknown } } };
};

// A DSM desktop session may require an additional CSRF token. Read the
// current value only when sending a same-origin request to this package.
export function packageRequest(
  view: "engine" | "grants",
  data: object,
  signal?: AbortSignal,
) {
  // MCP grants always require HTTPS, even for a direct LAN session.
  if (view === "grants" && window.location.protocol === "http:")
    return Promise.resolve(new Response(null, { status: 421 }));
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    "X-NekoPod": "1",
  };
  try {
    const desktop = window.parent as DSMWindow;
    if (
      desktop !== window &&
      desktop.location.origin === window.location.origin
    ) {
      const token = desktop.SYNO?.SDS?.Session?.SynoToken;
      if (typeof token === "string" && /^[\x21-\x7e]{1,4096}$/.test(token))
        headers["X-SYNO-TOKEN"] = token;
    }
  } catch {
    // A cross-origin parent has no authority over package requests.
  }
  return fetch(view === "grants" ? "./api.cgi?view=grants" : "./api.cgi", {
    method: "POST",
    credentials: "same-origin",
    mode: "same-origin",
    redirect: "error",
    cache: "no-store",
    headers,
    body: JSON.stringify(data),
    signal,
  });
}
