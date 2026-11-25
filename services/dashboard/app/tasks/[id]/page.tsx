import { notFound } from "next/navigation";
import { gates, tasks } from "../../../lib/fixtures";
import { GateActions } from "../../../components/GateActions";
import { PageHeader } from "../../../components/PageHeader";
import { StatusBadge } from "../../../components/StatusBadge";
import { Card, CardContent } from "../../../components/ui/card";

export default function TaskDetail({ params }: { params: { id: string } }) {
  const task = tasks.find((t) => t.id === params.id);
  if (!task) notFound();
  const mine = gates.filter((g) => g.taskId === task.id);
  return (
    <>
      <PageHeader title={task.title} description={task.summary} />
      <div className="mb-6 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
        <StatusBadge status={task.status} />
        <span>{task.tier}</span>
        <span>{task.repo}</span>
      </div>
      {task.prUrl ? (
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
      <h2 className="mb-2 text-lg font-semibold">What the agent did</h2>
      <p className="mb-6 text-sm text-muted-foreground">
        Run logs stay in the artifact store. A Langfuse project link is shown when <code>LANGFUSE_HOST</code> is set. It is not set in this sample.
      </p>
      <h2 className="mb-3 text-lg font-semibold">Decisions waiting</h2>
      {mine.length === 0 ? <p className="text-sm text-muted-foreground">No open gates.</p> : mine.map((g) => <GateActions key={g.id} gate={g} />)}
    </>
  );
}
