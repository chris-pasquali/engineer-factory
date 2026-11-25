import { labelStatus } from "@/lib/labels";
import { Badge } from "./ui/badge";

export function StatusBadge({ status }: { status: string }) {
  if (status === "needs_human") return <Badge variant="warning">{labelStatus(status)}</Badge>;
  if (status === "awaiting_review") return <Badge>{labelStatus(status)}</Badge>;
  return <Badge variant="secondary">{labelStatus(status)}</Badge>;
}
