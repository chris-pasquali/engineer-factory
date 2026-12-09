"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { getAuthed, storedToken } from "@/lib/client";
import { labelStageState } from "@/lib/labels";
import { pipelineViews, type PipelineView } from "@/lib/pipeline";
import { cn } from "@/lib/utils";
import { Badge } from "./ui/badge";

export function PipelineBoard() {
  const [views, setViews] = useState<PipelineView[]>(pipelineViews);
  const [live, setLive] = useState(false);

  useEffect(() => {
    let stop = false;
    async function tick() {
      const token = storedToken();
      if (!token) return;
      try {
        const res = await getAuthed("/v1/pipeline", token);
        if (!res.ok) return;
        const data = (await res.json()) as { tasks?: PipelineView[] };
        if (!stop && Array.isArray(data.tasks)) {
          setViews(data.tasks);
          setLive(true);
        }
      } catch {
        /* keep the last board */
      }
    }
    void tick();
    const timer = setInterval(() => void tick(), 8000);
    return () => {
      stop = true;
      clearInterval(timer);
    };
  }, []);

  return (
    <div>
      <p className="mb-4 text-xs text-muted-foreground">{live ? "Refreshing from the factory." : "Sample, until you sign in."}</p>
      {views.length === 0 ? (
        <p className="text-sm text-muted-foreground">No tasks yet.</p>
      ) : (
        <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
          {views.map((view) => (
            <Link
              key={view.task_id}
              href={`/tasks/${view.task_id}`}
              className={cn(
                "block rounded-lg border bg-card p-4",
                view.waiting ? "border-amber-500 bg-amber-50" : "border-border",
              )}
            >
              <span className="flex flex-wrap items-start justify-between gap-2">
                <span className="min-w-0 font-medium">{view.title}</span>
                {view.waiting ? (
                  <Badge variant="warning" className="shrink-0">
                    Needs you
                  </Badge>
                ) : null}
              </span>
              <span className="mt-1 block text-sm text-muted-foreground">
                {view.repo ? `${view.repo} · ` : ""}
                {view.current_label}
              </span>
              {view.reason ? <span className="mt-2 block text-sm leading-6">{view.reason}</span> : null}
              <span className="mt-3 flex flex-wrap gap-1">
                {view.stages.map((stage) => (
                  <span
                    key={stage.id}
                    className={cn(
                      "rounded-full border px-2 py-1 text-xs",
                      stage.id === view.current ? "border-primary font-medium" : "border-border text-muted-foreground",
                      stage.state === "waiting" && "border-amber-500 text-amber-950",
                    )}
                  >
                    {stage.label}: {labelStageState(stage.state)}
                  </span>
                ))}
              </span>
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
