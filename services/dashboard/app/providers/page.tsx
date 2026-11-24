"use client";

import { useState } from "react";
import { providers as seed, type Provider } from "../../lib/fixtures";

export default function ProvidersPage() {
  const [rows, setRows] = useState<Provider[]>(seed);
  const [name, setName] = useState("");
  const [kind, setKind] = useState("openai-compatible");
  return (
    <>
      <h1>Providers</h1>
      <p>Secrets stay as references. The dashboard never displays a provider key.</p>
      <table>
        <thead><tr><th>Name</th><th>Kind</th><th>Approved</th><th>Self-hosted</th><th>Secret</th><th></th></tr></thead>
        <tbody>
          {rows.map((p) => (
            <tr key={p.name}>
              <td>{p.name}</td>
              <td>{p.kind}</td>
              <td>{p.approved ? "yes" : "no"}</td>
              <td>{p.selfHosted ? "yes" : "no"}</td>
              <td>{p.secretRef || "—"}</td>
              <td><button type="button" className="secondary" onClick={() => setRows(rows.filter((r) => r.name !== p.name))}>Remove</button></td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="row">
        <input aria-label="Provider name" value={name} onChange={(e) => setName(e.target.value)} placeholder="name" />
        <select aria-label="Provider kind" value={kind} onChange={(e) => setKind(e.target.value)}>
          <option>anthropic</option>
          <option>openai</option>
          <option>openai-compatible</option>
          <option>ollama</option>
        </select>
        <button
          type="button"
          onClick={() => {
            const trimmed = name.trim();
            if (!trimmed || rows.some((r) => r.name === trimmed)) return;
            setRows([...rows, { name: trimmed, kind, approved: false, selfHosted: kind === "ollama", secretRef: kind === "ollama" ? "" : `vault:${trimmed}` }]);
            setName("");
          }}
        >
          Add provider
        </button>
      </div>
    </>
  );
}
