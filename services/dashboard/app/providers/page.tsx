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
                <TableCell data-label="Name">{p.name}</TableCell>
                <TableCell data-label="Kind">{p.kind}</TableCell>
                <TableCell data-label="Approved">{p.approved ? "yes" : "no"}</TableCell>
                <TableCell data-label="Self-hosted">{p.selfHosted ? "yes" : "no"}</TableCell>
                <TableCell data-label="Secret reference">{p.secretRef || "—"}</TableCell>
                <TableCell data-label="">
                  <Button type="button" variant="outline" size="sm" className="w-full sm:w-auto" onClick={() => setRows(rows.filter((r) => r.name !== p.name))}>
                    Remove
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <div className="mt-4 flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
        <Input aria-label="Provider name" value={name} onChange={(e) => setName(e.target.value)} placeholder="name" className="sm:max-w-xs" />
        <select
          aria-label="Provider kind"
          value={kind}
          onChange={(e) => setKind(e.target.value)}
          className="min-h-11 w-full rounded-md border border-input bg-background px-3 text-base sm:w-auto sm:text-sm"
        >
          <option>anthropic</option>
          <option>openai</option>
          <option>openai-compatible</option>
          <option>ollama</option>
        </select>
        <Button
          type="button"
          className="w-full sm:w-auto"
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
