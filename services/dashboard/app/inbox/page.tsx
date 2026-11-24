import { gates } from "../../lib/fixtures";
import { GateActions } from "../../components/GateActions";

export default function InboxPage() {
  return (
    <>
      <h1>Approvals</h1>
      <p>pr_review, plan_approval, and ask_human. Nothing on this page merges a pull request.</p>
      {gates.map((g) => <GateActions key={g.id} gate={g} />)}
    </>
  );
}
