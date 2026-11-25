import Link from "next/link";
import { tasks } from "../../lib/fixtures";
import { EmptyState } from "../../components/EmptyState";
import { PageHeader } from "../../components/PageHeader";
import { StatusBadge } from "../../components/StatusBadge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";

export default function TasksPage() {
  return (
    <>
      <PageHeader title="Tasks" description="Every request the factory is working on. A person still merges the pull request on GitHub." />
      {tasks.length === 0 ? (
        <EmptyState>No tasks yet. Label a GitHub issue factory, or create one from the command line.</EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>What</TableHead>
              <TableHead>Where it stands</TableHead>
              <TableHead>Model tier</TableHead>
              <TableHead>Repository</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {tasks.map((t) => (
              <TableRow key={t.id}>
                <TableCell data-label="What">
                  <Link href={`/tasks/${t.id}`} className="font-medium underline-offset-4 hover:underline">
                    {t.title}
                  </Link>
                </TableCell>
                <TableCell data-label="Where it stands">
                  <StatusBadge status={t.status} />
                </TableCell>
                <TableCell data-label="Model tier">{t.tier}</TableCell>
                <TableCell data-label="Repository">{t.repo}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </>
  );
}
