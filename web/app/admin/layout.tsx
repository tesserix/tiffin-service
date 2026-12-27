"use client";
import Link from "next/link";
import { usePathname, redirect } from "next/navigation";
import type { ReactNode } from "react";
import { Button, Loading } from "@/components/ui";
import { useSession } from "@/components/session";
import { AccountMenu } from "@/components/AccountMenu";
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
  { href: "/admin/inventory", label: "Inventory & P&L" },
  { href: "/admin/finance", label: "Finance" },
  { href: "/admin/loyalty", label: "Rewards & points" },
  { href: "/admin/reviews", label: "Reviews" },
  { href: "/admin/team", label: "Team access" },
  { href: "/admin/settings", label: "Settings" },
];

export default function AdminLayout({ children }: { children: ReactNode }) {
  const { user, ready } = useSession();
  const path = usePathname();
  if (!ready) return <Loading />;
  if (!user)
    return <main className="mx-auto max-w-md px-6 py-16 text-center"><h1 className="text-xl font-semibold">Sign in</h1><p className="mt-2 text-sm text-muted">Sign in to continue.</p><Link href="/login?next=/admin"><Button className="mt-6">Sign in</Button></Link></main>;
  const home = user.is_admin ? "/admin" : user.is_chef ? "/admin/queue" : "/admin/deliveries";
  const allowed = (href: string) => user.is_admin || (user.is_chef && ["/admin/queue", "/admin/reviews"].includes(href)) || (user.is_driver && href === "/admin/deliveries");
  if (path === "/admin" && !user.is_admin && (user.is_chef || user.is_driver)) redirect(home);
  if (!allowed(path))
    return (
      <main className="mx-auto max-w-md px-6 py-24 text-center">
        <p className="text-sm font-medium text-muted">404</p>
        <h1 className="mt-1 text-xl font-semibold">This page could not be found</h1>
        <Link href="/"><Button className="mt-6">Back to the menu</Button></Link>
      </main>
    );
  return (
    <div className="min-h-screen bg-cream">
      <header className="border-b border-line bg-white">
        <div className="mx-auto flex max-w-7xl items-center gap-2 px-4 py-3 sm:px-6">
          <Link href={home} className="flex items-center gap-4">
            <Logo sub={false} />
            <span className="hidden border-l border-line pl-4 text-sm font-medium text-brand sm:block">Kitchen</span>
          </Link>
          <div className="ml-auto">{user.is_admin && <NotificationBell staff />}</div>
          <AccountMenu user={user} staff />
        </div>
      </header>
      <div className="mx-auto flex max-w-7xl flex-col gap-5 px-4 py-4 sm:px-6 lg:flex-row lg:gap-8 lg:py-7">
        <nav className="flex gap-1 overflow-x-auto rounded-2xl border border-line bg-white p-2 lg:w-52 lg:shrink-0 lg:flex-col lg:self-start" aria-label="Owner">
          {nav.filter((n) => allowed(n.href)).map((n) => {
            const on = n.href === "/admin" ? path === "/admin" : path.startsWith(n.href);
            return <Link key={n.href} href={n.href} aria-current={on ? "page" : undefined} className={`whitespace-nowrap rounded-xl px-3 py-3 text-sm font-medium transition-colors ${on ? "bg-brand text-white" : "text-muted hover:bg-cream hover:text-ink"}`}>{n.label}</Link>;
          })}
        </nav>
        <main className="min-w-0 flex-1">{children}</main>
      </div>
    </div>
  );
}
