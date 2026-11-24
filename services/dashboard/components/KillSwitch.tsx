"use client";

import { useState } from "react";
import { killPath, postAuthed, storedToken } from "../lib/client";

export function KillSwitch() {
  const [reason, setReason] = useState("");
  const [note, setNote] = useState("Spend is running.");
  return (
    <section>
      <h2>Kill switch</h2>
      <p>Stops new spend for a scope. It does not merge or close a pull request.</p>
      <div className="row">
        <input aria-label="Kill reason" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="reason" />
        <button
          type="button"
          onClick={() => {
            if (!reason.trim()) {
              setNote("A reason is required.");
              return;
            }
            const path = killPath();
            void postAuthed(path, storedToken(), { scope: "global", reason: reason.trim() }).then(setNote);
          }}
        >
          Stop spend
        </button>
      </div>
      <p>{note}</p>
    </section>
  );
}
