import { routingYaml } from "../../lib/fixtures";

export default function RoutingPage() {
  return (
    <>
      <h1>Routing and budgets</h1>
      <p>There is no default per-task cap. A hard cap opens the budget gate. Tiers come from routing/tiers.yaml.</p>
      <pre className="card">{routingYaml}</pre>
      <table>
        <thead><tr><th>Tier</th><th>Use</th><th>Run budget</th></tr></thead>
        <tbody>
          <tr><td>T0</td><td>chores, self-hosted</td><td>$0.10</td></tr>
          <tr><td>T1</td><td>default implementer</td><td>$2.00</td></tr>
          <tr><td>T2</td><td>escalation</td><td>from the task cap</td></tr>
          <tr><td>T3</td><td>planner and complex work</td><td>from the task cap</td></tr>
        </tbody>
      </table>
    </>
  );
}
