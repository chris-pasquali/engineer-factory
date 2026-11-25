"use client";

import { useState } from "react";
import { starterWorkflow } from "../../lib/fixtures";
import { activate, propose, validateWorkflow, type WorkflowState } from "../../lib/workflows";
import { PageHeader } from "../../components/PageHeader";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { Label } from "../../components/ui/label";
import { Textarea } from "../../components/ui/textarea";

export default function WorkflowsPage() {
  const [state, setState] = useState<WorkflowState>({ yaml: starterWorkflow, status: "editing", proposed: "" });
  const [ack, setAck] = useState(false);
  const [message, setMessage] = useState("");
  const errors = validateWorkflow(state.yaml);
  return (
    <>
      <PageHeader
        title="Workflows"
        description="A workflow is the sequence of steps for a task. Your edit stays a draft until you propose it and then acknowledge the same text a second time. Custom steps must name a container image. A merge step is rejected, and the pull-request review gate cannot be removed."
      />
      <Textarea
        aria-label="Workflow YAML"
        value={state.yaml}
        onChange={(e) => setState({ ...state, yaml: e.target.value, status: state.status === "active" ? "active" : "editing" })}
        className="min-h-[220px] font-mono text-sm"
      />
      {errors.length ? (
        <ul className="mt-3 list-disc space-y-1 pl-5 text-sm text-destructive">
          {errors.map((e) => (
            <li key={e}>{e}</li>
          ))}
        </ul>
      ) : (
        <p className="mt-3 text-sm text-primary">YAML passes the factory checks.</p>
      )}
      <div className="mt-4 flex flex-col items-stretch gap-3 sm:flex-row sm:flex-wrap sm:items-center">
        <Button
          type="button"
          onClick={() => {
            setState(propose(state, state.yaml));
            setAck(false);
            setMessage("Proposed. Read the text below, then tick the box and activate.");
          }}
        >
          Propose
        </Button>
        <div className="flex min-h-11 items-center gap-3">
          <Checkbox id="ack" className="h-5 w-5" checked={ack} onCheckedChange={(value) => setAck(value === true)} />
          <Label htmlFor="ack" className="text-base sm:text-sm">
            I reviewed this diff
          </Label>
        </div>
        <Button
          type="button"
          variant="outline"
          onClick={() => {
            const next = activate(state, ack);
            setState(next.state);
            setMessage(next.error ?? "Active. The factory still cannot merge.");
          }}
        >
          Activate
        </Button>
        <span className="text-sm text-muted-foreground">Status: {state.status}</span>
      </div>
      {state.proposed ? <pre className="mt-4 rounded-lg border bg-card p-4 text-sm">{state.proposed}</pre> : null}
      {message ? <p className="mt-3 text-sm">{message}</p> : null}
    </>
  );
}
