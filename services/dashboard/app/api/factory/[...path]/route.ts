import { NextResponse } from "next/server";
import { assertNoMerge } from "../../../../lib/client";

export const dynamic = "force-dynamic";

async function forward(req: Request, path: string[]) {
  const rel = "/" + path.join("/");
  try {
    assertNoMerge(rel);
  } catch {
    return NextResponse.json({ error: "the dashboard cannot merge" }, { status: 403 });
  }
  const upstream = (process.env.FACTORY_API_URL ?? "").replace(/\/$/, "");
  if (!upstream) {
    return NextResponse.json({ error: "FACTORY_API_URL is unset" }, { status: 503 });
  }
  const res = await fetch(upstream + rel, {
    method: req.method,
    headers: {
      Authorization: req.headers.get("authorization") ?? "",
      "Content-Type": req.headers.get("content-type") ?? "application/json",
    },
    body: req.method === "GET" || req.method === "HEAD" ? undefined : await req.text(),
  });
  return new NextResponse(await res.text(), {
    status: res.status,
    headers: { "Content-Type": res.headers.get("content-type") ?? "application/json" },
  });
}

type Ctx = { params: { path: string[] } };

export function GET(req: Request, ctx: Ctx) {
  return forward(req, ctx.params.path);
}

export function POST(req: Request, ctx: Ctx) {
  return forward(req, ctx.params.path);
}
