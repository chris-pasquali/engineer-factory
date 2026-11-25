import "./globals.css";
import type { ReactNode } from "react";
import { AppShell } from "../components/AppShell";

export const metadata = {
  title: "Factory dashboard",
  description: "Operate the engineering factory. Humans merge.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>
        <AppShell>{children}</AppShell>
      </body>
    </html>
  );
}
