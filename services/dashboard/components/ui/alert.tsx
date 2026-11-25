import * as React from "react";
import { cn } from "@/lib/utils";

const Alert = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(({ className, ...props }, ref) => (
  <div
    ref={ref}
    role="status"
    className={cn("relative w-full rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-950", className)}
    {...props}
  />
));
Alert.displayName = "Alert";

export { Alert };
