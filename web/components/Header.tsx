"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { NotificationBell } from "./Notifications";
import { useCart } from "@/lib/cart";
import { Logo } from "./Logo";
import { useSession } from "./session";

export function Header() {
  const { user, address, logout, ready } = useSession();
  const cart = useCart();
  const path = usePathname();
  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  if (path.startsWith("/admin") || path === "/login") return null;
  return (
    <header className="sticky top-0 z-30 border-b border-line bg-white">
      <div className="mx-auto flex min-h-14 max-w-7xl flex-wrap items-center gap-1 px-2 py-1 sm:gap-4 sm:px-6">
        <Link href="/" aria-label="Mother's Den Tiffin Service home">
          <Logo />
        </Link>
        <Link
          href={user ? "/checkout" : "/login"}
          className="ml-2 hidden rounded-md border border-line px-1.5 sm:px-3 py-1.5 text-sm text-muted hover:bg-cream lg:block"
        >
          {address ? `Delivering to ${address.suburb} ${address.postcode}` : "Add delivery address"}
        </Link>
        <nav className="ml-auto flex items-center gap-1 text-sm font-medium max-sm:w-full max-sm:justify-between">
          {user && (
            <Link
              href="/rewards"
              className={`rounded-md px-1.5 sm:px-3 py-1.5 hover:bg-cream ${path === "/rewards" ? "bg-cream" : ""}`}
            >
              Rewards
            </Link>
          )}
          {user && (
            <Link
              href="/chat"
              className={`rounded-md px-1.5 sm:px-3 py-1.5 hover:bg-cream ${path === "/chat" ? "bg-cream" : ""}`}
            >
              Chat
            </Link>
          )}
          {user && (
            <Link
              href="/orders"
              className={`rounded-md px-1.5 sm:px-3 py-1.5 hover:bg-cream ${path === "/orders" ? "bg-cream" : ""}`}
            >
              Orders
            </Link>
          )}
          {ready &&
            (user ? (
              <button onClick={logout} className="rounded-md px-1.5 sm:px-3 py-1.5 hover:bg-cream">
                Sign out
              </button>
            ) : (
              <Link href="/login" className="rounded-md px-1.5 sm:px-3 py-1.5 hover:bg-cream">
                Sign in
              </Link>
            ))}
          <Link
            href="/checkout"
            aria-label={`Cart, ${meals} meals`}
            className="ml-1 inline-flex items-center rounded-md bg-ink px-3.5 py-1.5 text-white hover:bg-black"
          >
            <svg
              viewBox="0 0 24 24"
              aria-hidden
              className="mr-1.5 inline h-4 w-4 -translate-y-px"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M3 4h2l2.2 10.2a1 1 0 0 0 1 .8h8.6a1 1 0 0 0 1-.8L19 8H6.2" />
              <circle cx="9.5" cy="19" r="1.3" />
              <circle cx="16.5" cy="19" r="1.3" />
            </svg>
            <span className="tabular-nums">{meals}</span>
          </Link>
        </nav>
        {user && (
          <div className="absolute right-3 top-2.5 sm:static">
            <NotificationBell />
          </div>
        )}
      </div>
    </header>
  );
}
