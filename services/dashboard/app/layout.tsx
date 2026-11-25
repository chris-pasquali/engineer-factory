import "./globals.css";
import type { ReactNode } from "react";
import { Nav } from "../components/Nav";

export const metadata = {
  title: "Factory dashboard",
  description: "Operate the engineering factory. Humans merge.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>
        <div className="flex min-h-screen">
          <aside className="hidden w-56 shrink-0 border-r bg-card md:flex md:flex-col">
            <div className="px-5 pb-4 pt-5">
              <p className="text-sm font-semibold">Engineer factory</p>
              <p className="mt-1 text-xs leading-5 text-muted-foreground">You review and merge on GitHub. This app cannot merge.</p>
            </div>
            <Nav />
          </aside>
          <div className="flex min-w-0 flex-1 flex-col">
            <header className="border-b bg-card pt-3 md:hidden">
              <p className="px-4 pb-2 text-sm font-semibold">Engineer factory</p>
              <Nav />
            </header>
            <main className="mx-auto w-full max-w-5xl flex-1 px-4 py-6 sm:px-6">{children}</main>
          </div>
        </div>
      </body>
    </html>
  );
}
