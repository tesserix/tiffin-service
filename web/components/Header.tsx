"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Gift, MapPin, MessageCircle, ReceiptText, ShoppingBag, Utensils } from "lucide-react";
import { NotificationBell } from "./Notifications";
import { useCart } from "@/lib/cart";
import { Logo } from "./Logo";
import { useSession } from "./session";
import { AccountMenu } from "./AccountMenu";

const links = [
  { href: "/", label: "Menu", icon: Utensils },
  { href: "/orders", label: "Orders", icon: ReceiptText },
  { href: "/rewards", label: "Rewards", icon: Gift },
  { href: "/chat", label: "Chat", icon: MessageCircle },
];

export function Header() {
  const { user, address, ready } = useSession();
  const cart = useCart();
  const path = usePathname();
  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  if (path.startsWith("/admin") || path === "/login") return null;
  return (
    <header className="sticky top-0 z-30 border-b border-line bg-white/95 backdrop-blur">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-1 px-2 py-2 sm:gap-x-3 sm:px-6">
        <Link href="/" aria-label="Mother's Den Tiffin Service home" className="mr-auto flex">
          <Logo />
        </Link>
        <Link href={user ? "/checkout" : "/login"}
          className="mr-auto hidden max-w-52 items-center gap-1 rounded-full bg-brand-soft px-3 py-2 text-sm text-brand xl:flex">
          <MapPin size={16} className="shrink-0" />
          <span className="truncate">{address ? `${address.suburb} ${address.postcode}` : "Add delivery address"}</span>
        </Link>
        {user && (
          <nav aria-label="Customer" className="order-last flex w-full justify-between pt-1 lg:order-none lg:w-auto lg:gap-1 lg:pt-0">
            {links.map(({ href, label, icon: Icon }) => (
              <Link key={href} href={href} aria-current={path === href ? "page" : undefined}
                className="flex min-h-11 items-center gap-1 rounded-xl px-1.5 text-xs font-medium text-muted hover:bg-cream aria-[current=page]:bg-brand-soft aria-[current=page]:text-brand sm:gap-2 sm:px-3 sm:text-sm">
                <Icon size={16} />{label}
              </Link>
            ))}
          </nav>
        )}
        {user && <NotificationBell />}
        <Link href="/checkout" aria-label={`Cart, ${meals} meals`}
          className="flex min-h-11 items-center gap-1 rounded-full bg-brand px-3 text-sm font-semibold text-white hover:bg-brand-dark sm:gap-2 sm:px-4">
          <ShoppingBag size={17} /><span className="tabular-nums">{meals}</span>
        </Link>
        {ready && (user ? <AccountMenu user={user} /> :
          <Link href="/login" className="rounded-full px-2 py-3 text-sm font-semibold text-brand hover:bg-brand-soft">Sign in</Link>)}
      </div>
    </header>
  );
}
