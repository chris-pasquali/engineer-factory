export type WorkflowState = {
  yaml: string;
  status: "editing" | "proposed" | "active";
  proposed: string;
};

export function validateWorkflow(yaml: string): string[] {
  const errors: string[] = [];
  if (!/gate:\s*pr_review\b/.test(yaml)) {
    errors.push("pr_review gate is required and cannot be removed");
  }
  const lines = yaml.split("\n");
  lines.forEach((line, i) => {
    if (/^\s*(id|gate|role|type):\s*merge\s*$/.test(line)) {
      errors.push(`line ${i + 1}: merge steps are not allowed`);
    }
  });
  let inCustom = false;
  let sawImage = false;
  const flush = () => {
    if (inCustom && !sawImage) {
      errors.push("custom steps must set image: to an allowlisted container");
    }
    inCustom = false;
    sawImage = false;
  };
  for (const line of lines) {
    if (/^\s*-\s+id:/.test(line) || /^\s*type:\s+/.test(line)) {
      if (/type:\s*custom\b/.test(line)) {
        flush();
        inCustom = true;
      } else if (/^\s*-\s+id:/.test(line)) {
        flush();
      }
    }
    if (inCustom && /^\s*image:\s+\S+/.test(line)) sawImage = true;
    if (inCustom && /^\s*(script|eval|inline):\s+/.test(line)) {
      errors.push("custom steps cannot embed a script; use a container image");
    }
  }
  flush();
  return errors;
}

export function propose(state: WorkflowState, yaml: string): WorkflowState {
  const errors = validateWorkflow(yaml);
  if (errors.length) return state;
  return { yaml, status: "proposed", proposed: yaml };
}

export function activate(state: WorkflowState, ack: boolean): { state: WorkflowState; error?: string } {
  if (state.status !== "proposed") return { state, error: "propose the workflow before activation" };
  if (!ack) return { state, error: "activation requires a second acknowledgement of the diff" };
  if (state.yaml !== state.proposed) return { state, error: "the diff changed after it was proposed" };
  const errors = validateWorkflow(state.yaml);
  if (errors.length) return { state, error: errors[0] };
  return { state: { ...state, status: "active" } };
}
