"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useCart } from "@/lib/cart";
import { useSession } from "./session";

export function Header() {
  const { user, logout, ready } = useSession();
  const cart = useCart();
  const path = usePathname();
  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  if (path.startsWith("/admin")) return null;
  const link = (href: string, label: string) => (
    <Link href={href} className={`rounded-full px-3 py-1.5 text-sm transition-colors ${path === href ? "bg-saffron-soft text-saffron-dark" : "text-muted hover:text-ink"}`}>
      {label}
    </Link>
  );
  return (
    <header className="sticky top-0 z-30 border-b border-line bg-cream/90 backdrop-blur">
      <div className="mx-auto flex max-w-5xl items-center justify-between gap-3 px-4 py-3">
        <Link href="/" className="font-display text-xl font-semibold tracking-tight">
          Home <span className="text-saffron">Tiffin</span>
        </Link>
        <nav className="flex items-center gap-1">
          {link("/", "Menu")}
          {user && link("/orders", "My orders")}
          {user?.is_admin && link("/admin", "Owner")}
          {link("/checkout", meals ? `Cart (${meals})` : "Cart")}
          {ready &&
            (user ? (
              <button onClick={logout} className="ml-1 rounded-full px-3 py-1.5 text-sm text-muted hover:text-ink">Sign out</button>
            ) : (
              <Link href="/login" className="ml-1 rounded-full bg-ink px-4 py-1.5 text-sm text-cream">Sign in</Link>
            ))}
        </nav>
      </div>
    </header>
  );
}
