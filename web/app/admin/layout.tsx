"use client";
import Link from "next/link";
import { usePathname, redirect } from "next/navigation";
import { useState, type ReactNode } from "react";
import { Loading } from "@/components/ui";
import { useSession } from "@/components/session";
import { AccountMenu } from "@/components/AccountMenu";
import { Logo } from "@/components/Logo";

import { NotificationBell } from "@/components/Notifications";
import {
  BookOpen, Scale, Boxes, CalendarDays, ChartNoAxesCombined, ChefHat, ClipboardPlus, Gauge, Gift,
  LayoutDashboard, Megaphone, Menu, MessagesSquare, Settings, Star, Truck, Users, UsersRound, Utensils,
} from "lucide-react";
import { Dialog, DialogContent, DialogTitle, DialogTrigger } from "@/components/shadcn/dialog";

const groups = [
  { title: "Service", items: [
    { href: "/admin", label: "Dashboard", icon: LayoutDashboard },
    { href: "/admin/queue", label: "Kitchen", icon: ChefHat },
    { href: "/admin/deliveries", label: "Deliveries", icon: Truck },
    { href: "/admin/manual", label: "Manual order", icon: ClipboardPlus },
  ] },
  { title: "Menu", items: [
    { href: "/admin/menu", label: "Menu planner", icon: CalendarDays },
    { href: "/admin/items", label: "Items & thalis", icon: Utensils },
    { href: "/admin/recipes", label: "Recipes", icon: BookOpen },
    { href: "/admin/portions", label: "Portion sizes", icon: Scale },
    { href: "/admin/capacity", label: "Capacity", icon: Gauge },
  ] },
  { title: "Community", items: [
    { href: "/admin/marketing", label: "Marketing", icon: Megaphone },
    { href: "/admin/messages", label: "Messages", icon: MessagesSquare },
    { href: "/admin/reviews", label: "Reviews", icon: Star },
    { href: "/admin/customers", label: "Customers", icon: Users },
    { href: "/admin/loyalty", label: "Rewards & points", icon: Gift },
  ] },
  { title: "Business", items: [
    { href: "/admin/expenses", label: "My expenses", icon: ClipboardPlus },
    { href: "/admin/inventory", label: "Inventory & P&L", icon: Boxes },
    { href: "/admin/finance", label: "Finance", icon: ChartNoAxesCombined },
    { href: "/admin/team", label: "Team access", icon: UsersRound },
    { href: "/admin/settings", label: "Settings", icon: Settings },
  ] },
];

export default function AdminLayout({ children }: { children: ReactNode }) {
  const { user, ready } = useSession();
  const [open, setOpen] = useState(false);
  const path = usePathname();
  if (!ready) return <Loading />;
  if (!user)
    return <main className="mx-auto max-w-md px-6 py-16 text-center"><h1 className="text-xl font-semibold">Sign in</h1><p className="mt-2 text-sm text-muted">Sign in to continue.</p><Link href="/login?next=/admin" className="mt-6 inline-block rounded-xl bg-brand px-5 py-3 font-semibold text-white">Sign in</Link></main>;
  const home = user.is_admin ? "/admin" : user.is_chef ? "/admin/queue" : "/admin/deliveries";
  const allowed = (href: string) => user.is_admin || (user.is_chef && ["/admin/expenses", "/admin/queue", "/admin/recipes", "/admin/portions", "/admin/reviews"].includes(href)) || (user.is_driver && href === "/admin/deliveries");
  if (path === "/admin" && !user.is_admin && (user.is_chef || user.is_driver)) redirect(home);
  if (!allowed(path))
    return (
      <main className="mx-auto max-w-md px-6 py-24 text-center">
        <p className="text-sm font-medium text-muted">404</p>
        <h1 className="mt-1 text-xl font-semibold">This page could not be found</h1>
        <Link href="/" className="mt-6 inline-block rounded-xl bg-brand px-5 py-3 font-semibold text-white">Back to the menu</Link>
      </main>
    );
  const navigation = (
    <nav aria-label="Workspace" className="space-y-5 p-1">
      {groups.map(({ title, items }) => {
        const visible = items.filter(({ href }) => allowed(href) && !(user.is_admin && href === "/admin/expenses"));
        if (!visible.length) return null;
        return (
          <div key={title}>
            <h2 className="mb-1 px-3 text-[11px] font-semibold tracking-[.14em] text-muted uppercase">{title}</h2>
            {visible.map(({ href, label, icon: Icon }) => (
              <Link key={href} href={href} onClick={() => setOpen(false)}
                aria-current={path === href ? "page" : undefined}
                className="flex min-h-11 items-center gap-3 rounded-xl px-3 text-sm font-medium text-muted transition-colors hover:bg-cream hover:text-ink aria-[current=page]:bg-brand aria-[current=page]:text-white lg:min-h-10">
                <Icon aria-hidden size={17} />{label}
              </Link>
            ))}
          </div>
        );
      })}
    </nav>
  );
  return (
    <div className="min-h-screen bg-[#f5f7f6]" data-dashboard={path === "/admin" || undefined}>
      <header className="sticky top-0 z-30 border-b border-line bg-white/95 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-[94rem] items-center gap-1 px-2 sm:gap-3 sm:px-6">
          <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger aria-label="Open navigation" className="grid size-11 shrink-0 place-items-center rounded-xl hover:bg-cream lg:hidden">
              <Menu size={21} />
            </DialogTrigger>
            <DialogContent side="left" className="px-3">
              <DialogTitle className="mb-6 px-4 text-lg">Workspace</DialogTitle>
              {navigation}
            </DialogContent>
          </Dialog>
          <Link href={home} className="flex items-center gap-5">
            <Logo sub={false} />
            <span className="hidden border-l border-line pl-5 text-sm font-medium text-muted sm:block">
              {user.is_admin ? "Owner workspace" : user.is_chef ? "Kitchen workspace" : "Delivery workspace"}
            </span>
          </Link>
          <div className="ml-auto">{(user.is_admin || user.is_chef) && <NotificationBell staff />}</div>
          <AccountMenu user={user} staff />
        </div>
      </header>
      <div className="mx-auto flex max-w-[94rem] gap-7 px-3 sm:px-6">
        <aside className="sticky top-16 hidden h-[calc(100dvh-4rem)] w-56 shrink-0 overflow-y-auto border-x border-line bg-paper px-2 py-5 lg:block">
          {navigation}
        </aside>
        <main className="min-w-0 flex-1 py-5 sm:py-7" tabIndex={path === "/admin" ? 0 : undefined}>{children}</main>
      </div>
    </div>
  );
}
