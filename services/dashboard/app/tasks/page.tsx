import Link from "next/link";
import { tasks } from "../../lib/fixtures";

export default function TasksPage() {
  return (
    <>
      <h1>Tasks</h1>
      <table>
        <thead>
          <tr><th>Title</th><th>Status</th><th>Tier</th><th>Repo</th></tr>
        </thead>
        <tbody>
          {tasks.map((t) => (
            <tr key={t.id}>
              <td><Link href={`/tasks/${t.id}`}>{t.title}</Link></td>
              <td className={t.status === "needs_human" ? "needs" : undefined}>{t.status}</td>
              <td>{t.tier}</td>
              <td>{t.repo}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
