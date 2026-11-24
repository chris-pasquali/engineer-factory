export type Task = {
  id: string;
  title: string;
  status: string;
  tier: string;
  repo: string;
  prUrl?: string;
  summary: string;
};

export type Gate = {
  id: string;
  taskId: string;
  type: "pr_review" | "plan_approval" | "ask_human" | "budget";
  prompt: string;
};

export type Provider = {
  name: string;
  kind: string;
  approved: boolean;
  selfHosted: boolean;
  secretRef: string;
};

export type UsageRow = {
  model: string;
  provider: string;
  tokens: number;
  usd: number;
};

export const tasks: Task[] = [
  { id: "task-1", title: "Fix the auth check", status: "needs_human", tier: "T1", repo: "acme/pilot", summary: "Verifier flagged a secret. Waiting on Chris." },
  { id: "task-2", title: "Add health endpoint", status: "awaiting_review", tier: "T1", repo: "acme/pilot", prUrl: "https://github.com/acme/pilot/pull/4", summary: "PR open. A human merges it." },
  { id: "task-3", title: "Plan the migration", status: "running", tier: "T2", repo: "acme/pilot", summary: "Waiting on plan approval." },
];

export const gates: Gate[] = [
  { id: "g-pr", taskId: "task-2", type: "pr_review", prompt: "Review the health endpoint pull request." },
  { id: "g-plan", taskId: "task-3", type: "plan_approval", prompt: "Approve the migration plan before execute." },
  { id: "g-ask", taskId: "task-1", type: "ask_human", prompt: "Which auth header should the handler accept?" },
];

export const providers: Provider[] = [
  { name: "anthropic", kind: "anthropic", approved: true, selfHosted: false, secretRef: "vault:anthropic" },
  { name: "openai", kind: "openai", approved: true, selfHosted: false, secretRef: "vault:openai" },
  { name: "ollama", kind: "ollama", approved: true, selfHosted: true, secretRef: "" },
];

export const usage: UsageRow[] = [
  { model: "claude-haiku-4-5", provider: "anthropic", tokens: 1200, usd: 0.02 },
  { model: "qwen2.5-coder:7b", provider: "ollama", tokens: 4000, usd: 0 },
];

export const routingYaml = `routing:
  version: 1
  rules:
    - name: default
      use: { tier: T1, budget_usd: 2 }
      ladder: [T2, T3, human]
`;

export const starterWorkflow = `workflow: standard
steps:
  - id: implement
    role: implementer
  - id: pr-review
    gate: pr_review
`;
