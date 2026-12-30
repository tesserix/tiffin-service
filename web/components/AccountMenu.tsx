"use client";
import Link from "next/link";
import { useState } from "react";
import { ChevronDown, LogOut, Mail, MapPin, MessageCircle, ReceiptText, Settings, Store } from "lucide-react";
import { cognito } from "@/lib/api";
import type { User } from "@/lib/types";
import { useSession } from "./session";
import { Popover, PopoverContent, PopoverTrigger } from "./shadcn/popover";

function Avatar({ user }: { user: User }) {
  const [failed, setFailed] = useState(false);
  const words = (user.name.trim() || user.email).split(/\s+/);
  const initials = words[0][0] + (words.length > 1 ? words[words.length - 1][0] : "");
  return (
    <span aria-hidden className="grid size-9 shrink-0 place-items-center overflow-hidden rounded-full bg-brand text-sm font-semibold text-white ring-2 ring-white">
      {!failed && user.picture?.startsWith("https://lh3.googleusercontent.com/") ? (
        // The photo is private to this session and should bypass image optimization caches.
        // eslint-disable-next-line @next/next/no-img-element
        <img src={user.picture} alt="" width={36} height={36} referrerPolicy="no-referrer"
          className="size-full object-cover" onError={() => setFailed(true)} />
      ) : initials.toUpperCase()}
    </span>
  );
}

export function AccountMenu({ user, staff = false }: { user: User; staff?: boolean }) {
  const { logout, address } = useSession();
  const [open, setOpen] = useState(false);
  const name = user.name.trim() || user.email.split("@")[0];
  const role = staff ? (user.is_admin ? "Kitchen admin" : user.is_chef ? "Chef" : "Delivery") : "Customer";
  const links = staff ? [
    ...(user.is_admin ? [{ href: "/admin/settings", label: "Settings", icon: Settings }] : []),
    ...(user.is_admin ? [{ href: "/admin/messages", label: "Messages", icon: MessageCircle }] : []),
    { href: cognito ? "https://mothersden.fe3dr.com/" : "/", label: "View customer site", icon: Store },
  ] : [
    { href: "/orders", label: "My orders", icon: ReceiptText },
    { href: "/meal-updates", label: "Meal updates", icon: Mail },
    { href: "/expenses", label: "My expenses", icon: ReceiptText },
    { href: "/address", label: address ? `Delivery to ${address.suburb}` : "Delivery address", icon: MapPin },
  ];
  const avatar = <Avatar key={user.picture || user.id} user={user} />;
  const row = "flex min-h-11 w-full items-center gap-3 rounded-xl px-3 text-sm font-medium hover:bg-brand-soft";
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger aria-label={`Account for ${name}`}
        className="flex min-h-11 min-w-11 items-center justify-center gap-2 rounded-full p-1 hover:bg-brand-soft data-[state=open]:bg-brand-soft md:pr-3">
        {avatar}
        <span className="hidden max-w-28 truncate text-sm font-semibold md:block">{name.split(" ")[0]}</span>
        <ChevronDown size={15} className="hidden text-muted md:block" />
      </PopoverTrigger>
      <PopoverContent align="end" sideOffset={10} collisionPadding={12} aria-label="My account"
        className="max-h-[var(--radix-popover-content-available-height)] w-80 max-w-[calc(100vw-24px)] overflow-y-auto rounded-2xl p-2 shadow-xl">
        <div className="mb-1 flex items-center gap-3 rounded-xl bg-brand-soft p-4">
          {avatar}
          <div className="min-w-0 [overflow-wrap:anywhere]">
            <p className="text-xs font-medium text-leaf">{role}</p>
            <p className="font-semibold">{name}</p>
            <p className="text-sm text-muted">{user.email}</p>
          </div>
        </div>
        {links.map(({ href, label, icon: Icon }) => (
          <Link key={href} href={href} onClick={() => setOpen(false)} className={row}>
            <Icon size={17} className="shrink-0 text-brand" />{label}
          </Link>
        ))}
        <div className="mt-1 border-t border-line pt-1">
          <button onClick={logout} className={row}><LogOut size={17} />Sign out</button>
        </div>
      </PopoverContent>
    </Popover>
  );
}
