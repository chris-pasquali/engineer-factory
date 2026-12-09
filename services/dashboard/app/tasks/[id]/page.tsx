import { gates, tasks } from "../../../lib/fixtures";
import { pipelineFor } from "../../../lib/pipeline";
import { GateActions } from "../../../components/GateActions";
import { PageHeader } from "../../../components/PageHeader";
import { PipelineStages } from "../../../components/PipelineStages";
import { StatusBadge } from "../../../components/StatusBadge";
import { Card, CardContent } from "../../../components/ui/card";

export default function TaskDetail({ params }: { params: { id: string } }) {
  const task = tasks.find((t) => t.id === params.id);
  const view = pipelineFor(params.id) ?? null;
  const mine = gates.filter((g) => g.taskId === params.id);
  return (
    <>
      <PageHeader
        title={task?.title ?? view?.title ?? params.id}
        description={task?.summary ?? view?.reason ?? "This task loads from the factory after you sign in."}
      />
      <div className="mb-6 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
        <StatusBadge status={task?.status ?? view?.status ?? "running"} />
        <span>{task?.tier ?? "—"}</span>
        <span>{task?.repo ?? view?.repo ?? ""}</span>
      </div>
      {task?.prUrl ? (
        <Card className="mb-6">
          <CardContent className="py-4 text-sm">
            Pull request:{" "}
            <a className="break-all font-medium underline-offset-4 hover:underline" href={task.prUrl}>
              {task.prUrl}
            </a>
            . A person merges this on GitHub. This page has no merge button.
          </CardContent>
        </Card>
      ) : null}
      <PipelineStages taskId={params.id} initial={view} />
      <h2 className="mb-3 text-lg font-semibold">Decisions waiting</h2>
      {mine.length === 0 ? <p className="text-sm text-muted-foreground">No open gates.</p> : mine.map((g) => <GateActions key={g.id} gate={g} />)}
    </>
  );
}
