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
        <header className="top">
          <strong>Engineer factory</strong>
          <Nav />
        </header>
        <main>{children}</main>
      </body>
    </html>
  );
}
