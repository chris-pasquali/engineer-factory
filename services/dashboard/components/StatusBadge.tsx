import { labelStatus } from "@/lib/labels";
import { Badge } from "./ui/badge";

export function StatusBadge({ status }: { status: string }) {
  const label = <span className="whitespace-nowrap">{labelStatus(status)}</span>;
  if (status === "needs_human") return <Badge variant="warning" className="shrink-0">{label}</Badge>;
  if (status === "awaiting_review") return <Badge className="shrink-0">{label}</Badge>;
  return <Badge variant="secondary" className="shrink-0">{label}</Badge>;
}
