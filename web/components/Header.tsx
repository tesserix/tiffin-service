"use client";
import { useRef } from "react";
import Image from "next/image";
import group from "@/lib/invite.json";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { QrCode, X, Gift, MapPin, MessageCircle, ReceiptText, ShoppingBag, Utensils } from "lucide-react";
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

function WhatsAppGroup() {
  const dialog = useRef<HTMLDialogElement>(null);
  return (
    <aside aria-label="Mother’s Den menu group" className="border-b border-line bg-brand-soft text-brand-dark">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-center gap-x-2 px-1 text-xs sm:gap-x-5 sm:px-2 sm:text-sm">
        <Link href="/reviews" className="inline-flex min-h-11 items-center font-semibold hover:underline underline-offset-4">Reviews</Link>
        <span className="hidden md:inline">Get weekly menus from Mother’s Den</span>
        <a href={group.invite} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center gap-2 font-semibold hover:underline underline-offset-4">
          <MessageCircle size={17} aria-hidden />Join WhatsApp group
        </a>
        <button type="button" aria-label="Show QR code" onClick={() => dialog.current?.showModal()} className="inline-flex min-h-11 items-center gap-1 font-medium">
          <QrCode size={17} aria-hidden /><span className="sr-only sm:not-sr-only">Show </span>QR code
        </button>
      </div>
      <dialog ref={dialog} aria-labelledby="menu-group-title" className="m-auto max-h-[90dvh] w-[min(92vw,22rem)] rounded-2xl bg-white p-5 text-center text-ink backdrop:bg-black/50">
        <div className="flex items-center justify-between gap-3">
          <h2 id="menu-group-title" className="font-semibold">Mother’s Den menu group</h2>
          <button aria-label="Close QR code" className="rounded-lg p-2 hover:bg-cream" onClick={() => dialog.current?.close()}><X size={20} /></button>
        </div>
        <Image unoptimized src="/mothers-den-whatsapp.png" width={246} height={246} className="mx-auto my-3 rounded-xl" alt="Scan to join Mother’s Den Menu Groups on WhatsApp" />
        <p className="mb-4 text-sm text-muted">Scan with your phone or open the invitation below. Group members may see your phone number.</p>
        <a className="block rounded-lg bg-emerald-800 p-3 font-semibold text-white" href={group.invite} target="_blank" rel="noopener noreferrer">Open WhatsApp</a>
      </dialog>
    </aside>
  );
}

export function Header() {
  const { user, address, ready } = useSession();
  const cart = useCart();
  const path = usePathname();
  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  if (path.startsWith("/admin") || path === "/login") return null;
  return (
    <>
    <header className="sticky top-0 z-30 border-b border-line bg-white/95 backdrop-blur">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-1 px-2 py-2 sm:gap-x-3 sm:px-6">
        <Link href="/" aria-label="Mother's Den Tiffin Service home" className="mr-auto flex">
          <Logo />
        </Link>
        <Link href={user ? "/address" : "/login?next=/address"}
          className="mr-auto hidden max-w-56 items-center gap-1 rounded-full bg-brand-soft px-3 py-2 text-sm text-brand xl:flex">
          <MapPin size={16} className="shrink-0" />
          <span className="truncate">{address ? `${address.suburb} ${address.postcode}` : "Add delivery address"}</span>
        </Link>
        {ready && (
          <nav aria-label="Customer" className="order-last mt-1 grid w-full grid-flow-col auto-cols-fr gap-1 border-t border-line pt-1 lg:order-none lg:mt-0 lg:flex lg:w-auto lg:border-0 lg:pt-0">
            {links.filter(({ href }) => user || href === "/" || href === "/rewards").map(({ href, label, icon: Icon }) => (
              <Link key={href} href={href} aria-current={path === href ? "page" : undefined}
                className="flex min-h-11 flex-col items-center justify-center gap-1 rounded-xl text-xs font-medium text-muted hover:bg-cream aria-[current=page]:bg-brand-soft aria-[current=page]:font-semibold aria-[current=page]:text-brand sm:flex-row sm:gap-2 sm:px-3 sm:text-sm">
                <Icon size={16} />{label}
              </Link>
            ))}
          </nav>
        )}
        {user && <NotificationBell />}
        <Link href="/checkout" aria-label={`Cart, ${meals} ${meals === 1 ? "meal" : "meals"}`}
          className="flex min-h-11 items-center gap-1 rounded-xl bg-brand px-3 text-sm font-semibold text-white hover:bg-brand-dark sm:gap-2 sm:px-4">
          <ShoppingBag size={17} /><span className="hidden sm:inline">Cart</span><span className="tabular-nums">{meals}</span>
        </Link>
        {ready && (user ? <AccountMenu user={user} /> :
          <Link href="/login" className="rounded-full px-2 py-3 text-sm font-semibold text-brand hover:bg-brand-soft">Sign in</Link>)}
      </div>
    </header>
    <WhatsAppGroup />
    </>
  );
}
