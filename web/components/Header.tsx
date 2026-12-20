"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useCart } from "@/lib/cart";
import { Logo } from "./Logo";
import { useSession } from "./session";

export function Header() {
  const { user, address, logout, ready } = useSession();
  const cart = useCart();
  const path = usePathname();
  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  if (path.startsWith("/admin")) return null;
  return (
    <header className="sticky top-0 z-30 border-b border-line bg-white">
      <div className="mx-auto flex h-14 max-w-7xl items-center gap-4 px-6">
        <Link href="/" aria-label="Mother's Den Tiffin Service home"><Logo /></Link>
        <Link href={user ? "/checkout" : "/login"} className="ml-2 hidden rounded-md border border-line px-3 py-1.5 text-sm text-muted hover:bg-cream sm:block">
          {address ? `Delivering to ${address.suburb} ${address.postcode}` : "Add delivery address"}
        </Link>
        <nav className="ml-auto flex items-center gap-1 text-sm font-medium">
          {user && <Link href="/rewards" className={`rounded-md px-3 py-1.5 hover:bg-cream ${path === "/rewards" ? "bg-cream" : ""}`}>Rewards</Link>}
          {user && <Link href="/orders" className={`rounded-md px-3 py-1.5 hover:bg-cream ${path === "/orders" ? "bg-cream" : ""}`}>Orders</Link>}
          {user?.is_admin && <Link href="/admin" className="rounded-md px-3 py-1.5 hover:bg-cream">Owner</Link>}
          {ready && (user ? (
            <button onClick={logout} className="rounded-md px-3 py-1.5 hover:bg-cream">Sign out</button>
          ) : (
            <Link href="/login" className="rounded-md px-3 py-1.5 hover:bg-cream">Sign in</Link>
          ))}
          <Link href="/checkout" aria-label={`Cart, ${meals} meals`} className="ml-1 rounded-md bg-ink px-3.5 py-1.5 text-white hover:bg-black">Cart · <span className="tabular-nums">{meals}</span></Link>
        </nav>
      </div>
    </header>
  );
}
