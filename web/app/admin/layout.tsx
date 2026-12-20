"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { Button, Loading } from "@/components/ui";
import { useSession } from "@/components/session";
import { Logo } from "@/components/Logo";

import { NotificationBell } from "@/components/Notifications";
const nav = [
  { href: "/admin", label: "Dashboard" },
  { href: "/admin/queue", label: "Kitchen" },
  { href: "/admin/messages", label: "Messages" },
  { href: "/admin/deliveries", label: "Deliveries" },
  { href: "/admin/menu", label: "Menu planner" },
  { href: "/admin/items", label: "Items & thalis" },
  { href: "/admin/capacity", label: "Capacity" },
  { href: "/admin/customers", label: "Customers" },
  { href: "/admin/finance", label: "Finance" },
  { href: "/admin/loyalty", label: "Rewards & points" },
  { href: "/admin/reviews", label: "Reviews" },
  { href: "/admin/settings", label: "Settings" },
];

export default function AdminLayout({ children }: { children: ReactNode }) {
  const { user, ready, logout } = useSession();
  const path = usePathname();
  if (!ready) return <Loading />;
  if (!user)
    return <main className="mx-auto max-w-md px-6 py-16 text-center"><h1 className="text-xl font-semibold">Sign in</h1><p className="mt-2 text-sm text-muted">Sign in to continue.</p><Link href="/login?next=/admin"><Button className="mt-6">Sign in</Button></Link></main>;
  if (!user.is_admin && !(user.is_chef && path === "/admin/messages"))
    return (
      <main className="mx-auto max-w-md px-6 py-24 text-center">
        <p className="text-sm font-medium text-muted">404</p>
        <h1 className="mt-1 text-xl font-semibold">This page could not be found</h1>
        <Link href="/"><Button className="mt-6">Back to the menu</Button></Link>
      </main>
    );
  return (
    <div className="relative mx-auto flex max-w-7xl flex-col gap-6 px-4 py-6 lg:flex-row">
      <aside className="lg:w-52 lg:shrink-0">
        <Link href="/admin" className="mb-5 hidden lg:block"><Logo sub={false} /><span className="mt-1 block text-xs text-muted">Kitchen team</span></Link>
        <div className="absolute right-4 top-4 z-20">
          <NotificationBell staff />
        </div>
        <nav className="no-scrollbar max-lg:mr-12 -mx-4 flex gap-1 overflow-x-auto px-4 lg:mx-0 lg:flex-col lg:px-0" aria-label="Owner">
          {nav.filter((n) => user.is_admin || n.href === "/admin/messages").map((n) => {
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
      <main className="min-w-0 flex-1 lg:pr-12">{children}</main>
    </div>
  );
}
