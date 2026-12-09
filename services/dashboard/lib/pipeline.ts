export type StageState = "pending" | "running" | "passed" | "failed" | "skipped" | "waiting";

export type PipelineStage = {
  id: string;
  label: string;
  state: StageState;
  model?: string;
  tier?: string;
  duration_sec?: number;
  cost_usd?: number;
  reason?: string;
  output?: string;
};

export type PipelineView = {
  task_id: string;
  title: string;
  status: string;
  repo?: string;
  waiting: boolean;
  current: string;
  current_label: string;
  reason?: string;
  stages: PipelineStage[];
};

const stageOrder = [
  ["intake", "Intake"],
  ["plan", "Plan"],
  ["plan_approval", "Plan approval"],
  ["implement", "Implement"],
  ["verify", "Verify and scan"],
  ["review", "Review"],
  ["fix", "Fix rounds"],
  ["pr_opened", "PR opened"],
  ["waiting", "Waiting on you"],
] as const;

function stages(overrides: Record<string, Partial<PipelineStage>>): PipelineStage[] {
  return stageOrder.map(([id, label]) => ({
    id,
    label,
    state: "pending",
    ...overrides[id],
  }));
}

export const pipelineViews: PipelineView[] = [
  {
    task_id: "task-1",
    title: "Fix the auth check",
    status: "needs_human",
    repo: "acme/pilot",
    waiting: true,
    current: "waiting",
    current_label: "Waiting on you",
    reason: "Which auth header should the handler accept?",
    stages: stages({
      intake: { state: "passed", duration_sec: 4 },
      plan: { state: "skipped" },
      plan_approval: { state: "skipped" },
      implement: {
        state: "failed",
        model: "qwen2.5-coder:7b",
        tier: "T1",
        duration_sec: 86,
        cost_usd: 0,
        reason: "Climbed after a failing test, then asked you.",
        output: "implement failed\nThe handler still accepts an empty Authorization header.",
      },
      verify: {
        state: "failed",
        duration_sec: 12,
        reason: "Verifier flagged a secret.",
        output: "gitleaks: possible token in auth.go\nosv-scanner: no known vulnerability",
      },
      review: { state: "skipped" },
      fix: { state: "skipped" },
      pr_opened: { state: "pending" },
      waiting: {
        state: "waiting",
        reason: "Which auth header should the handler accept?",
        output: "Which auth header should the handler accept?",
      },
    }),
  },
  {
    task_id: "task-2",
    title: "Add health endpoint",
    status: "awaiting_review",
    repo: "acme/pilot",
    waiting: true,
    current: "waiting",
    current_label: "Waiting on you",
    reason: "The pull request is open for you to review. You merge it on GitHub.",
    stages: stages({
      intake: { state: "passed", duration_sec: 3 },
      plan: { state: "skipped" },
      plan_approval: { state: "skipped" },
      implement: {
        state: "passed",
        model: "claude-sonnet-4-5",
        tier: "T1",
        duration_sec: 140,
        cost_usd: 0.18,
        output: "Added GET /healthz and a test.",
      },
      verify: { state: "passed", duration_sec: 22, output: "Tests passed. Scanners reported nothing." },
      review: { state: "passed", model: "claude-haiku-4-5", tier: "T1", duration_sec: 15, cost_usd: 0.01, output: "Advisory review: the handler returns 200 with no body." },
      fix: { state: "skipped" },
      pr_opened: { state: "passed", output: "https://github.com/acme/pilot/pull/4" },
      waiting: {
        state: "waiting",
        reason: "The pull request is open for you to review. You merge it on GitHub.",
        output: "Review the health endpoint pull request. A person merges it on GitHub.",
      },
    }),
  },
  {
    task_id: "task-3",
    title: "Plan the migration",
    status: "running",
    repo: "acme/pilot",
    waiting: true,
    current: "plan_approval",
    current_label: "Plan approval",
    reason: "Waiting for you to approve the plan.",
    stages: stages({
      intake: { state: "passed", duration_sec: 5 },
      plan: {
        state: "passed",
        model: "claude-opus-4-5",
        tier: "T3",
        duration_sec: 64,
        cost_usd: 0.82,
        output: "Move the auth check into middleware, then add the health route in a second task.",
      },
      plan_approval: {
        state: "waiting",
        reason: "Waiting for you to approve the plan.",
        output: "Approve the migration plan before any code changes.",
      },
      implement: { state: "pending" },
      verify: { state: "pending" },
      review: { state: "pending" },
      fix: { state: "pending" },
      pr_opened: { state: "pending" },
      waiting: { state: "pending" },
    }),
  },
];

export function pipelineFor(id: string): PipelineView | undefined {
  return pipelineViews.find((view) => view.task_id === id);
}

export function formatCost(usd?: number): string {
  if (!usd) return "—";
  return `$${usd.toFixed(2)}`;
}

export function formatDuration(sec?: number): string {
  if (!sec) return "—";
  if (sec < 60) return `${sec}s`;
  const minutes = Math.floor(sec / 60);
  const seconds = sec % 60;
  return seconds === 0 ? `${minutes}m` : `${minutes}m ${seconds}s`;
}
