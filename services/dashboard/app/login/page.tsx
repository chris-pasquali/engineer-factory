"use client";

import { useState } from "react";
import { authHeader } from "../../lib/client";

export default function LoginPage() {
  const [token, setToken] = useState("");
  const [note, setNote] = useState("");
  return (
    <>
      <h1>Sign in</h1>
      <p>Uses the existing factory admin bearer token. The token is kept in this browser tab and is not written into the page.</p>
      <form
        className="login"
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
        <label>
          Factory token
          <input type="password" value={token} onChange={(e) => setToken(e.target.value)} autoComplete="current-password" />
        </label>
        <button type="submit">Save token</button>
      </form>
      {note ? <p>{note}</p> : null}
    </>
  );
}
