"use client";
import Link from "next/link";
import { useDeliveryDetails } from "@/components/DeliveryDetails";
import { useSession } from "@/components/session";
import { Loading } from "@/components/ui";

export default function AddressPage() {
  const { user, ready } = useSession();
  const { details } = useDeliveryDetails(true);
  if (!ready) return <Loading />;
  return (
    <main className="mx-auto max-w-xl space-y-5 px-4 py-8">
      <h1 className="font-display text-3xl">Delivery address</h1>
      {user ? details : <Link className="block font-semibold text-brand" href="/login?next=/address">Sign in to save your address</Link>}
      <Link className="block text-center font-semibold text-brand" href="/">Back to menu</Link>
    </main>
  );
}
