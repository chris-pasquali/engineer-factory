import { usage } from "../../lib/fixtures";
import { EmptyState } from "../../components/EmptyState";
import { PageHeader } from "../../components/PageHeader";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";

export default function UsagePage() {
  const total = usage.reduce((n, row) => n + row.usd, 0);
  return (
    <>
      <PageHeader
        title="Cost"
        description={`Self-hosted models stay at $0 and still count tokens. Sample total $${total.toFixed(2)}.`}
      />
      {usage.length === 0 ? (
        <EmptyState>No model usage recorded yet.</EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Provider</TableHead>
              <TableHead>Model</TableHead>
              <TableHead>Tokens</TableHead>
              <TableHead>USD</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {usage.map((row) => (
              <TableRow key={row.model}>
                <TableCell>{row.provider}</TableCell>
                <TableCell>{row.model}</TableCell>
                <TableCell>{row.tokens}</TableCell>
                <TableCell>{row.usd.toFixed(2)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </>
  );
}
