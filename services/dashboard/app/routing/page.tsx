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
      <pre className="mb-4 overflow-auto rounded-lg border bg-card p-4 text-sm">{routingYaml}</pre>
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
            <TableCell>T0</TableCell>
            <TableCell>chores, self-hosted</TableCell>
            <TableCell>$0.10</TableCell>
          </TableRow>
          <TableRow>
            <TableCell>T1</TableCell>
            <TableCell>default implementer</TableCell>
            <TableCell>$2.00</TableCell>
          </TableRow>
          <TableRow>
            <TableCell>T2</TableCell>
            <TableCell>escalation</TableCell>
            <TableCell>from the task cap</TableCell>
          </TableRow>
          <TableRow>
            <TableCell>T3</TableCell>
            <TableCell>planner and complex work</TableCell>
            <TableCell>from the task cap</TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </>
  );
}
