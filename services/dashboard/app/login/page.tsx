"use client";

import { useState } from "react";
import { authHeader } from "../../lib/client";
import { PageHeader } from "../../components/PageHeader";
import { Button } from "../../components/ui/button";
import { Card, CardContent } from "../../components/ui/card";
import { Input } from "../../components/ui/input";
import { Label } from "../../components/ui/label";

export default function LoginPage() {
  const [token, setToken] = useState("");
  const [note, setNote] = useState("");
  return (
    <>
      <PageHeader
        title="Sign in"
        description="Paste the factory admin token. It stays in this browser tab and is not written into the page."
      />
      <Card className="max-w-md">
        <CardContent className="pt-6">
          <form
            className="grid gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              try {
                authHeader(token);
                sessionStorage.setItem("factory_token", token.trim());
                setNote("Token stored for this tab.");
              } catch (err) {
                setNote(err instanceof Error ? err.message : "sign-in failed");
              }
            }}
          >
            <Label htmlFor="token">Factory token</Label>
            <Input id="token" type="password" value={token} onChange={(e) => setToken(e.target.value)} autoComplete="current-password" />
            <Button type="submit">Save token</Button>
          </form>
          {note ? <p className="mt-3 text-sm text-muted-foreground">{note}</p> : null}
        </CardContent>
      </Card>
    </>
  );
}
