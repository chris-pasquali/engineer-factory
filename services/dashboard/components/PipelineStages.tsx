"use client";

import { useEffect, useState } from "react";
import { getAuthed, storedToken } from "@/lib/client";
import { labelStageState } from "@/lib/labels";
import { formatCost, formatDuration, type PipelineStage, type PipelineView } from "@/lib/pipeline";
import { cn } from "@/lib/utils";
import { Card, CardContent } from "./ui/card";

const stateClass: Record<string, string> = {
  pending: "border-border bg-card text-muted-foreground",
  running: "border-primary bg-accent text-accent-foreground",
  passed: "border-primary/40 bg-card",
  failed: "border-destructive bg-card text-destructive",
  skipped: "border-border bg-muted/40 text-muted-foreground",
  waiting: "border-amber-500 bg-amber-50 text-amber-950",
};

export function PipelineStages({ taskId, initial }: { taskId: string; initial: PipelineView | null }) {
  const [view, setView] = useState<PipelineView | null>(initial);
  const [open, setOpen] = useState<string | null>(null);
  const [live, setLive] = useState(false);

  useEffect(() => {
    let stop = false;
    async function tick() {
      const token = storedToken();
      if (!token) return;
      try {
        const res = await getAuthed(`/v1/tasks/${taskId}/pipeline`, token);
        if (!res.ok) return;
        const data = (await res.json()) as PipelineView;
        if (!stop && data?.stages?.length) {
          setView(data);
          setLive(true);
        }
      } catch {
        /* keep the last view */
      }
    }
    void tick();
    const timer = setInterval(() => void tick(), 8000);
    return () => {
      stop = true;
      clearInterval(timer);
    };
  }, [taskId]);

  if (!view) {
    return <p className="text-sm text-muted-foreground">Sign in to load this task from the factory. It is not in the sample.</p>;
  }

  const selected = view.stages.find((stage) => stage.id === open) ?? null;

  return (
    <section className="mb-8" aria-label="Pipeline">
      <div className="mb-3 flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="text-lg font-semibold">Pipeline</h2>
        <p className="text-xs text-muted-foreground">{live ? "Refreshing from the factory." : "Sample, until you sign in."}</p>
      </div>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {view.stages.map((stage) => (
          <button
            key={stage.id}
            type="button"
            aria-pressed={open === stage.id}
            onClick={() => setOpen((current) => (current === stage.id ? null : stage.id))}
            className={cn(
              "min-h-11 rounded-md border px-3 py-2 text-left",
              stateClass[stage.state] ?? stateClass.pending,
              open === stage.id && "ring-2 ring-ring",
            )}
          >
            <span className="flex items-center justify-between gap-2">
              <span className="font-medium">{stage.label}</span>
              <span className="text-xs uppercase tracking-wide">{labelStageState(stage.state)}</span>
            </span>
            <span className="mt-1 block text-xs leading-5 text-current/80">
              {[stage.model, stage.tier].filter(Boolean).join(" · ") || "No model yet"}
              {" · "}
              {formatDuration(stage.duration_sec)}
              {" · "}
              {formatCost(stage.cost_usd)}
            </span>
            {stage.reason ? <span className="mt-1 block text-xs leading-5">{stage.reason}</span> : null}
          </button>
        ))}
      </div>
      {selected ? <StageOutput stage={selected} /> : null}
    </section>
  );
}

function StageOutput({ stage }: { stage: PipelineStage }) {
  return (
    <Card className="mt-3">
      <CardContent className="py-4">
        <h3 className="mb-2 text-sm font-semibold">{stage.label}</h3>
        <pre className="text-sm leading-6">{stage.output || "No output recorded for this step."}</pre>
      </CardContent>
    </Card>
  );
}
