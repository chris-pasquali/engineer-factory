export const navItems = [
  { href: "/", label: "Needs you" },
  { href: "/tasks", label: "Tasks" },
  { href: "/pipeline", label: "Pipeline" },
  { href: "/inbox", label: "Approvals" },
  { href: "/usage", label: "Cost" },
  { href: "/providers", label: "Providers" },
  { href: "/routing", label: "Routing" },
  { href: "/workflows", label: "Workflows" },
  { href: "/login", label: "Sign in" },
] as const;

const statusLabels: Record<string, string> = {
  needs_human: "Needs you",
  awaiting_review: "Waiting for your review",
  running: "Working",
};

export function labelStatus(status: string): string {
  return statusLabels[status] ?? status;
}

const stageStateLabels: Record<string, string> = {
  pending: "Pending",
  running: "Running",
  passed: "Passed",
  failed: "Failed",
  skipped: "Skipped",
  waiting: "Waiting",
};

export function labelStageState(state: string): string {
  return stageStateLabels[state] ?? state;
}

const gateLabels: Record<string, string> = {
  pr_review: "Review the pull request",
  plan_approval: "Approve the plan",
  ask_human: "Answer a question",
  budget: "Approve more spend",
  outcome_review: "Decide what to do next",
};

export function labelGate(type: string): string {
  return gateLabels[type] ?? type;
}

export const keptGates = ["pr_review", "plan_approval", "ask_human", "budget", "outcome_review"] as const;
