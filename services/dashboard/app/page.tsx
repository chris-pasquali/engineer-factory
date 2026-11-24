import Link from "next/link";
import { tasks, usage } from "../lib/fixtures";
import { KillSwitch } from "../components/KillSwitch";

export default function OverviewPage() {
  const needs = tasks.filter((t) => t.status === "needs_human");
  const spend = usage.reduce((n, row) => n + row.usd, 0);
  return (
    <>
      <p className="banner">Sample data. Sign in with the factory admin token to call the API. This UI cannot merge.</p>
      <h1>Overview</h1>
      <div className="grid">
        <div className="card"><span>Needs human</span><strong className="needs">{needs.length}</strong></div>
        <div className="card"><span>Open tasks</span><strong>{tasks.length}</strong></div>
        <div className="card"><span>Sample spend</span><strong>${spend.toFixed(2)}</strong></div>
      </div>
      <h2>Needs human</h2>
      <ul>
        {needs.map((t) => (
          <li key={t.id}><Link href={`/tasks/${t.id}`}>{t.title}</Link> — {t.summary}</li>
        ))}
      </ul>
      <KillSwitch />
    </>
  );
}
