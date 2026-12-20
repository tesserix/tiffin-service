"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useCart } from "@/lib/cart";
import { useSession } from "./session";

export function Header() {
  const { user, address, logout, ready } = useSession();
  const cart = useCart();
  const path = usePathname();
  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  if (path.startsWith("/admin")) return null;
  return (
    <header className="sticky top-0 z-30 border-b border-line bg-white/95 backdrop-blur">
      <div className="mx-auto flex max-w-6xl items-center gap-3 px-4 py-3">
        <Link href="/" className="text-2xl font-extrabold tracking-tight text-brand">tiffin</Link>
        <Link href={user ? "/checkout" : "/login"} className="ml-1 hidden items-center gap-2 rounded-full bg-cream px-4 py-2 text-sm font-semibold hover:bg-line sm:flex">
          <span aria-hidden>📍</span>
          <span>{address ? `${address.suburb} ${address.postcode}` : "Add delivery address"}</span>
        </Link>
        <nav className="ml-auto flex items-center gap-1.5 text-sm font-semibold">
          {user && <Link href="/orders" className={`rounded-full px-3.5 py-2 hover:bg-cream ${path === "/orders" ? "bg-cream" : ""}`}>Orders</Link>}
          {user?.is_admin && <Link href="/admin" className="rounded-full px-3.5 py-2 hover:bg-cream">Owner</Link>}
          {ready && (user ? (
            <button onClick={logout} className="rounded-full px-3.5 py-2 hover:bg-cream">Sign out</button>
          ) : (
            <Link href="/login" className="rounded-full bg-cream px-4 py-2 hover:bg-line">Sign in</Link>
          ))}
          <Link href="/checkout" aria-label={`Cart, ${meals} meals`} className="flex items-center gap-2 rounded-full bg-ink px-4 py-2 text-white hover:bg-black">
            <span aria-hidden>🛒</span><span className="tabular-nums">{meals}</span>
          </Link>
        </nav>
      </div>
    </header>
  );
}
