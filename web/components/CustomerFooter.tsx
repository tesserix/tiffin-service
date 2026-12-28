"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useSession } from "@/components/session";
import { money } from "@/lib/format";

export function FoodNotice() {
  return (
    <div className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm leading-relaxed text-amber-950">
      <strong>Food allergies &amp; dietary restrictions</strong>
      <p>We cook with care in the same home kitchen we use for our family. Meals may contain gluten and other allergens. We can’t prevent all cross-contact or guarantee special diets. Please don’t order if you have food allergies or dietary restrictions.</p>
    </div>
  );
}

export function DeliveryNotice() {
  const { config } = useSession();
  const rule = config?.delivery_radius;
  if (!rule) return null;
  return (
    <div className="space-y-1 text-sm leading-relaxed text-muted">
      <p>Over {rule.threshold_km} km by road, the food minimum is <strong className="text-brand">A{money(rule.minimum_cents)} per delivery</strong>, before fees.</p>
      <p>Bulk and party orders within {rule.party_km} km are welcome. <Link className="font-semibold text-brand underline underline-offset-2" href="/chat">Ask about availability</Link></p>
    </div>
  );
}

export function CustomerFooter() {
  const path = usePathname();
  if (path.startsWith("/admin") || path === "/policies") return null;
  return (
    <footer className="mx-auto max-w-4xl space-y-4 px-5 pb-28 pt-5 text-sm">
      {path === "/" && <><DeliveryNotice /><FoodNotice /></>}
      <Link className="inline-block py-2 font-semibold text-brand underline underline-offset-4" href="/policies">Privacy &amp; ordering terms</Link>
    </footer>
  );
}
