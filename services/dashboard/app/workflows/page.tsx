"use client";

import { useState } from "react";
import { starterWorkflow } from "../../lib/fixtures";
import { activate, propose, validateWorkflow, type WorkflowState } from "../../lib/workflows";

export default function WorkflowsPage() {
  const [state, setState] = useState<WorkflowState>({ yaml: starterWorkflow, status: "editing", proposed: "" });
  const [ack, setAck] = useState(false);
  const [message, setMessage] = useState("");
  const errors = validateWorkflow(state.yaml);
  return (
    <>
      <h1>Workflows</h1>
      <p>Operator edits stay drafts until a second acknowledgement activates them. Custom steps are container images. Merge steps are rejected.</p>
      <textarea aria-label="Workflow YAML" value={state.yaml} onChange={(e) => setState({ ...state, yaml: e.target.value, status: state.status === "active" ? "active" : "editing" })} />
      {errors.length ? <ul className="error">{errors.map((e) => <li key={e}>{e}</li>)}</ul> : <p className="ok">YAML passes the factory checks.</p>}
      <div className="row">
        <button type="button" onClick={() => { setState(propose(state, state.yaml)); setAck(false); setMessage("Proposed. Compare the diff, then acknowledge."); }}>Propose</button>
        <label><input type="checkbox" checked={ack} onChange={(e) => setAck(e.target.checked)} /> I reviewed this diff</label>
        <button
          type="button"
          className="secondary"
          onClick={() => {
            const next = activate(state, ack);
            setState(next.state);
            setMessage(next.error ?? "Active. The factory still cannot merge.");
          }}
        >
          Activate
        </button>
        <span>Status: {state.status}</span>
      </div>
      {state.proposed ? <pre className="card">{state.proposed}</pre> : null}
      {message ? <p>{message}</p> : null}
    </>
  );
}
