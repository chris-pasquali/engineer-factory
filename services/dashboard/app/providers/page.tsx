"use client";

import { useState } from "react";
import { providers as seed, type Provider } from "../../lib/fixtures";
import { EmptyState } from "../../components/EmptyState";
import { PageHeader } from "../../components/PageHeader";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";

export default function ProvidersPage() {
  const [rows, setRows] = useState<Provider[]>(seed);
  const [name, setName] = useState("");
  const [kind, setKind] = useState("openai-compatible");
  return (
    <>
      <PageHeader title="Providers" description="A provider is a place models are called. The dashboard stores a secret reference, never the key itself." />
      {rows.length === 0 ? (
        <EmptyState>No providers yet. Add one by name. Leave the key in your secret store.</EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>Kind</TableHead>
              <TableHead>Approved</TableHead>
              <TableHead>Self-hosted</TableHead>
              <TableHead>Secret reference</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((p) => (
              <TableRow key={p.name}>
                <TableCell>{p.name}</TableCell>
                <TableCell>{p.kind}</TableCell>
                <TableCell>{p.approved ? "yes" : "no"}</TableCell>
                <TableCell>{p.selfHosted ? "yes" : "no"}</TableCell>
                <TableCell>{p.secretRef || "—"}</TableCell>
                <TableCell>
                  <Button type="button" variant="outline" size="sm" onClick={() => setRows(rows.filter((r) => r.name !== p.name))}>
                    Remove
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <div className="mt-4 flex flex-wrap items-center gap-2">
        <Input aria-label="Provider name" value={name} onChange={(e) => setName(e.target.value)} placeholder="name" className="max-w-xs" />
        <select
          aria-label="Provider kind"
          value={kind}
          onChange={(e) => setKind(e.target.value)}
          className="h-9 rounded-md border border-input bg-background px-3 text-sm"
        >
          <option>anthropic</option>
          <option>openai</option>
          <option>openai-compatible</option>
          <option>ollama</option>
        </select>
        <Button
          type="button"
          onClick={() => {
            const trimmed = name.trim();
            if (!trimmed || rows.some((r) => r.name === trimmed)) return;
            setRows([...rows, { name: trimmed, kind, approved: false, selfHosted: kind === "ollama", secretRef: kind === "ollama" ? "" : `vault:${trimmed}` }]);
            setName("");
          }}
        >
          Add provider
        </Button>
      </div>
    </>
  );
}
