"use client";

import { useState } from "react";
import { killPath, postAuthed, storedToken } from "../lib/client";
import { Button } from "./ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "./ui/card";
import { Input } from "./ui/input";

export function KillSwitch() {
  const [reason, setReason] = useState("");
  const [note, setNote] = useState("Spend is running.");
  return (
    <Card className="mt-8">
      <CardHeader>
        <CardTitle>Stop new spend</CardTitle>
        <CardDescription>This pauses new model spend. It does not merge or close a pull request.</CardDescription>
      </CardHeader>
      <CardContent>
        <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
          <Input
            aria-label="Kill reason"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="Why are you stopping spend?"
            className="sm:max-w-sm"
          />
          <Button
            type="button"
            variant="destructive"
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
          </Button>
        </div>
        <p className="mt-3 text-sm text-muted-foreground">{note}</p>
      </CardContent>
    </Card>
  );
}
