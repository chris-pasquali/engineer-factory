"use client";

import { useState } from "react";
import type { Gate } from "../lib/fixtures";
import { gateAnswerPath, postAuthed, storedToken } from "../lib/client";
import { labelGate } from "../lib/labels";
import { Button } from "./ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "./ui/card";
import { Textarea } from "./ui/textarea";

export function GateActions({ gate }: { gate: Gate }) {
  const [note, setNote] = useState("");
  const [comment, setComment] = useState("");
  const decisions = gate.type === "ask_human" ? (["answered"] as const) : (["approved", "rejected"] as const);
  return (
    <Card className="mb-3">
      <CardHeader>
        <CardTitle>{labelGate(gate.type)}</CardTitle>
        <CardDescription>
          {gate.type}
          {" · "}
          {gate.prompt}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {gate.type === "ask_human" ? (
          <Textarea aria-label="Answer" value={comment} onChange={(e) => setComment(e.target.value)} rows={3} className="mb-3" />
        ) : null}
        <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
          {decisions.map((decision) => (
            <Button
              key={decision}
              type="button"
              className="w-full sm:w-auto"
              variant={decision === "rejected" ? "outline" : "default"}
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
            </Button>
          ))}
        </div>
        {note ? <p className="mt-3 text-sm text-muted-foreground">{note}</p> : null}
      </CardContent>
    </Card>
  );
}
