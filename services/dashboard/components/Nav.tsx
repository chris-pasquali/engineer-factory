import Link from "next/link";

const links = [
  ["/", "Overview"],
  ["/tasks", "Tasks"],
  ["/inbox", "Approvals"],
  ["/usage", "Usage"],
  ["/providers", "Providers"],
  ["/routing", "Routing"],
  ["/workflows", "Workflows"],
  ["/login", "Sign in"],
];

export function Nav() {
  return (
    <nav>
      {links.map(([href, label]) => (
        <Link key={href} href={href}>
          {label}
        </Link>
      ))}
    </nav>
  );
}
