"use client";

import { useState } from "react";
import type { Gate } from "../lib/fixtures";
import { gateAnswerPath, postAuthed, storedToken } from "../lib/client";

export function GateActions({ gate }: { gate: Gate }) {
  const [note, setNote] = useState("");
  const [comment, setComment] = useState("");
  const decisions = gate.type === "ask_human" ? (["answered"] as const) : (["approved", "rejected"] as const);
  return (
    <article className="card" style={{ marginBottom: "0.6rem" }}>
      <strong>{gate.type}</strong>
      <p>{gate.prompt}</p>
      {gate.type === "ask_human" ? (
        <textarea aria-label="Answer" value={comment} onChange={(e) => setComment(e.target.value)} rows={3} />
      ) : null}
      <div className="row">
        {decisions.map((decision) => (
          <button
            key={decision}
            type="button"
            className={decision === "rejected" ? "secondary" : undefined}
            onClick={() => {
              if (decision === "answered" && !comment.trim()) {
                setNote("An answer is required.");
                return;
              }
              void postAuthed(gateAnswerPath(gate.id), storedToken(), {
                decision,
                comment: comment.trim(),
              }).then(setNote);
            }}
          >
            {decision === "approved" ? "Approve" : decision === "rejected" ? "Reject" : "Answer"}
          </button>
        ))}
      </div>
      {note ? <p className="ok">{note}</p> : null}
    </article>
  );
}
