import { Card, CardContent } from "./ui/card";

export function EmptyState({ children }: { children: string }) {
  return (
    <Card>
      <CardContent className="py-8 text-sm text-muted-foreground">{children}</CardContent>
    </Card>
  );
}
