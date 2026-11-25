import { gates } from "../../lib/fixtures";
import { EmptyState } from "../../components/EmptyState";
import { GateActions } from "../../components/GateActions";
import { PageHeader } from "../../components/PageHeader";

export default function InboxPage() {
  return (
    <>
      <PageHeader
        title="Approvals"
        description="Gates stay: pr_review, plan_approval, ask_human, budget, and outcome_review. Approving here records your decision. It does not merge."
      />
      {gates.length === 0 ? (
        <EmptyState>Nothing is waiting for approval.</EmptyState>
      ) : (
        gates.map((g) => <GateActions key={g.id} gate={g} />)
      )}
    </>
  );
}
