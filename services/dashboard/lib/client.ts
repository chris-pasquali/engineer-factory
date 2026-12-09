const blocked = ["/merge", "/v1/merge"];

export type GateDecision = "approved" | "rejected" | "answered";

export function assertNoMerge(path: string): void {
  if (blocked.some((p) => path === p || path.endsWith("/merge"))) {
    throw new Error("the dashboard cannot merge");
  }
}

export function gateAnswerPath(id: string): string {
  const path = `/v1/gates/${id}/answer`;
  assertNoMerge(path);
  return path;
}

export function killPath(): string {
  const path = "/v1/controls/kill";
  assertNoMerge(path);
  return path;
}

export function authHeader(token: string): Record<string, string> {
  if (!token.trim()) throw new Error("factory token required");
  return { Authorization: `Bearer ${token.trim()}`, "Content-Type": "application/json" };
}

export function proxyPath(path: string): string {
  assertNoMerge(path);
  return `/api/factory${path}`;
}

export function storedToken(): string {
  if (typeof sessionStorage === "undefined") return "";
  return sessionStorage.getItem("factory_token") ?? "";
}

export async function getAuthed(
  path: string,
  token: string,
  fetchImpl: typeof fetch = fetch,
): Promise<Response> {
  return fetchImpl(proxyPath(path), { headers: authHeader(token) });
}

export async function postAuthed(
  path: string,
  token: string,
  body: unknown,
  fetchImpl: typeof fetch = fetch,
): Promise<string> {
  if (!token.trim()) return "Sign in with the factory token before posting.";
  const url = proxyPath(path);
  const res = await fetchImpl(url, {
    method: "POST",
    headers: authHeader(token),
    body: JSON.stringify(body),
  });
  if (!res.ok) return `Factory returned ${res.status}. Nothing was merged.`;
  return `Posted ${path}.`;
}
