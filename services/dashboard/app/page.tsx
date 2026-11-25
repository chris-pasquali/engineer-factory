import Link from "next/link";
import { tasks, usage } from "../lib/fixtures";
import { KillSwitch } from "../components/KillSwitch";
import { PageHeader } from "../components/PageHeader";
import { StatusBadge } from "../components/StatusBadge";
import { Alert } from "../components/ui/alert";
import { Card, CardContent, CardHeader, CardTitle } from "../components/ui/card";

export default function OverviewPage() {
  const needs = tasks.filter((t) => t.status === "needs_human");
  const spend = usage.reduce((n, row) => n + row.usd, 0);
  return (
    <>
      <Alert className="mb-6">
        These screens use sample data until you sign in with the factory token. This app cannot merge a pull request.
      </Alert>
      <PageHeader
        title="Needs you"
        description="Start here. These are the tasks waiting on a person. Open one, answer the question or approve the plan, then review the pull request on GitHub."
      />
      <div className="grid gap-3 sm:grid-cols-3">
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-sm font-medium text-muted-foreground">Waiting on you</CardTitle>
          </CardHeader>
          <CardContent className="text-3xl font-semibold">{needs.length}</CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-sm font-medium text-muted-foreground">Open tasks</CardTitle>
          </CardHeader>
          <CardContent className="text-3xl font-semibold">{tasks.length}</CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-sm font-medium text-muted-foreground">Sample spend</CardTitle>
          </CardHeader>
          <CardContent className="text-3xl font-semibold">${spend.toFixed(2)}</CardContent>
        </Card>
      </div>
      <h2 className="mb-3 mt-8 text-lg font-semibold">Waiting on a person</h2>
      {needs.length === 0 ? (
        <p className="text-sm text-muted-foreground">Nothing is waiting. New requests will show up here.</p>
      ) : (
        <ul className="space-y-2">
          {needs.map((t) => (
            <li key={t.id}>
              <Link href={`/tasks/${t.id}`} className="flex items-start justify-between gap-3 rounded-lg border bg-card px-4 py-3 hover:bg-muted/50">
                <span className="min-w-0">
                  <span className="font-medium">{t.title}</span>
                  <span className="mt-1 block text-sm text-muted-foreground">{t.summary}</span>
                </span>
                <StatusBadge status={t.status} />
              </Link>
            </li>
          ))}
        </ul>
      )}
      <KillSwitch />
    </>
  );
}
