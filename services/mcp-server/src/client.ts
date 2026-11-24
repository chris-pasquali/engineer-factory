export type FactoryConfig = {
  baseUrl: string;
  token: string;
};

export function loadConfig(): FactoryConfig {
  const baseUrl = (process.env.FACTORY_URL || "http://localhost:8080").replace(/\/$/, "");
  const token =
    process.env.FACTORY_TOKEN ||
    process.env.FACTORY_ADMIN_TOKEN ||
    "dev-admin-token-change-me";
  return { baseUrl, token };
}

export async function apiJSON<T>(
  cfg: FactoryConfig,
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const res = await fetch(`${cfg.baseUrl}${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${cfg.token}`,
      ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  if (!res.ok) {
    throw new Error(`factory API ${res.status}: ${text}`);
  }
  return text ? (JSON.parse(text) as T) : ({} as T);
}
