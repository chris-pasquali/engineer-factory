"use client";

import { useEffect, useState, type ReactNode } from "react";
import { usePathname } from "next/navigation";
import { Nav } from "./Nav";
import { Button } from "./ui/button";

export function AppShell({ children }: { children: ReactNode }) {
  const path = usePathname();
  const [open, setOpen] = useState(false);

  useEffect(() => {
    setOpen(false);
  }, [path]);

  return (
    <div className="flex min-h-screen">
      <aside className="hidden w-56 shrink-0 border-r bg-card lg:flex lg:flex-col">
        <div className="px-5 pb-4 pt-5">
          <p className="text-sm font-semibold">Engineer factory</p>
          <p className="mt-1 text-xs leading-5 text-muted-foreground">You review and merge on GitHub. This app cannot merge.</p>
        </div>
        <Nav />
      </aside>
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 border-b bg-card lg:hidden">
          <div className="flex items-center justify-between gap-3 px-4 py-3">
            <div className="min-w-0">
              <p className="text-sm font-semibold">Engineer factory</p>
              <p className="truncate text-xs text-muted-foreground">You merge on GitHub</p>
            </div>
            <Button
              type="button"
              variant="outline"
              aria-expanded={open}
              aria-controls="section-menu"
              onClick={() => setOpen((value) => !value)}
            >
              {open ? "Close" : "Menu"}
            </Button>
          </div>
          {open ? (
            <div id="section-menu" className="border-t pb-2">
              <Nav onNavigate={() => setOpen(false)} />
            </div>
          ) : null}
        </header>
        <main className="mx-auto w-full max-w-5xl flex-1 px-4 py-5 sm:px-6 sm:py-6">{children}</main>
      </div>
    </div>
  );
}
