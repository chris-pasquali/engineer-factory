import { notFound } from "next/navigation";
import { gates, tasks } from "../../../lib/fixtures";
import { GateActions } from "../../../components/GateActions";

export default function TaskDetail({ params }: { params: { id: string } }) {
  const task = tasks.find((t) => t.id === params.id);
  if (!task) notFound();
  const mine = gates.filter((g) => g.taskId === task.id);
  return (
    <>
      <h1>{task.title}</h1>
      <p>{task.summary}</p>
      <p>Status <strong className={task.status === "needs_human" ? "needs" : undefined}>{task.status}</strong> · {task.tier} · {task.repo}</p>
      {task.prUrl ? <p>Pull request: <a href={task.prUrl}>{task.prUrl}</a>. A person merges this on GitHub.</p> : null}
      <h2>Transcript</h2>
      <p>Run logs stay in the artifact store. A Langfuse project link is shown when <code>LANGFUSE_HOST</code> is set. It is not set in this sample.</p>
      <h2>Gates</h2>
      {mine.length === 0 ? <p>No open gates.</p> : mine.map((g) => <GateActions key={g.id} gate={g} />)}
    </>
  );
}
