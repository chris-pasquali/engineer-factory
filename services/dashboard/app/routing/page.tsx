import { routingYaml } from "../../lib/fixtures";
import { PageHeader } from "../../components/PageHeader";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";

export default function RoutingPage() {
  return (
    <>
      <PageHeader
        title="Routing and budgets"
        description="The factory picks a cheaper model first and steps up if the work fails. There is no default per-task cap. Hitting a hard cap opens the budget gate. Tiers come from routing/tiers.yaml."
      />
      <pre className="mb-4 rounded-lg border bg-card p-4 text-sm">{routingYaml}</pre>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Tier</TableHead>
            <TableHead>Used for</TableHead>
            <TableHead>Run budget</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <TableCell data-label="Tier">T0</TableCell>
            <TableCell data-label="Used for">chores, self-hosted</TableCell>
            <TableCell data-label="Run budget">$0.10</TableCell>
          </TableRow>
          <TableRow>
            <TableCell data-label="Tier">T1</TableCell>
            <TableCell data-label="Used for">default implementer</TableCell>
            <TableCell data-label="Run budget">$2.00</TableCell>
          </TableRow>
          <TableRow>
            <TableCell data-label="Tier">T2</TableCell>
            <TableCell data-label="Used for">escalation</TableCell>
            <TableCell data-label="Run budget">from the task cap</TableCell>
          </TableRow>
          <TableRow>
            <TableCell data-label="Tier">T3</TableCell>
            <TableCell data-label="Used for">planner and complex work</TableCell>
            <TableCell data-label="Run budget">from the task cap</TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </>
  );
}
