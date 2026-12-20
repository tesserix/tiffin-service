"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { Button, Card, Loading } from "@/components/ui";
import { useSession } from "@/components/session";
import { Logo } from "@/components/Logo";

const nav = [
  { href: "/admin", label: "Dashboard" },
  { href: "/admin/queue", label: "Kitchen" },
  { href: "/admin/deliveries", label: "Deliveries" },
  { href: "/admin/menu", label: "Menu planner" },
  { href: "/admin/items", label: "Items & thalis" },
  { href: "/admin/capacity", label: "Capacity" },
  { href: "/admin/customers", label: "Customers" },
  { href: "/admin/loyalty", label: "Rewards & points" },
  { href: "/admin/reviews", label: "Reviews" },
  { href: "/admin/settings", label: "Settings" },
];

export default function AdminLayout({ children }: { children: ReactNode }) {
  const { user, ready, logout } = useSession();
  const path = usePathname();
  if (!ready) return <Loading />;
  if (!user)
    return <main className="mx-auto max-w-md px-4 py-16 text-center"><h1 className="text-2xl font-semibold">Owner site</h1><p className="mt-2 text-muted">Sign in with the owner account.</p><Link href="/login"><Button className="mt-6">Sign in</Button></Link></main>;
  if (!user.is_admin)
    return (
      <main className="mx-auto max-w-md px-4 py-16">
        <Card>
          <h1 className="text-2xl font-semibold">This account can&apos;t use the owner site</h1>
          <p className="mt-2 text-muted">{user.email} is signed in as a customer. The owner site is limited to the shop owner&apos;s account.</p>
          <div className="mt-5 flex gap-2"><Link href="/"><Button>Back to the menu</Button></Link><Button variant="ghost" onClick={logout}>Sign out</Button></div>
        </Card>
      </main>
    );
  return (
    <div className="mx-auto flex max-w-7xl flex-col gap-6 px-4 py-6 lg:flex-row">
      <aside className="lg:w-52 lg:shrink-0">
        <Link href="/admin" className="mb-5 hidden lg:block"><Logo sub={false} /><span className="mt-1 block text-xs text-muted">Owner site</span></Link>
        <nav className="no-scrollbar -mx-4 flex gap-1 overflow-x-auto px-4 lg:mx-0 lg:flex-col lg:px-0" aria-label="Owner">
          {nav.map((n) => {
            const on = n.href === "/admin" ? path === "/admin" : path.startsWith(n.href);
            return <Link key={n.href} href={n.href} className={`whitespace-nowrap rounded-md px-3 py-1.5 text-sm font-medium transition-colors ${on ? "bg-ink text-white" : "text-muted hover:bg-cream hover:text-ink"}`}>{n.label}</Link>;
          })}
        </nav>
        <div className="mt-6 hidden border-t border-line pt-4 text-sm text-muted lg:block">
          <p className="truncate">{user.email}</p>
          <Link href="/" className="mt-1 block hover:text-ink">View customer site</Link>
          <button onClick={logout} className="mt-1 hover:text-ink">Sign out</button>
        </div>
      </aside>
      <main className="min-w-0 flex-1">{children}</main>
    </div>
  );
}
