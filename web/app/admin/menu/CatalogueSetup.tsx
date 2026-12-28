"use client";
import Link from "next/link";
import { useState } from "react";
import { Button, ErrorNote } from "@/components/ui";
import type { Item } from "@/lib/types";
import { addMissing, legacyItems, repair, repairs, transferCovers } from "./catalogueSeed";

export function CatalogueSetup({ items, reload }: { items: Item[]; reload: () => void }) {
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState<string | null>(null);
  const covers = legacyItems(items).length;
  async function run(action: (report: (text: string) => void) => Promise<string>) {
    setBusy(true);
    setMessage("Checking catalogue…");
    setError(null);
    try {
      setMessage(await action(setMessage));
    } catch (e) {
      setMessage("");
      setError((e as Error).message + " Check Items & thalis for partially saved dishes.");
    } finally {
      setBusy(false);
      reload();
    }
  }
  return (
    <details className="rounded-xl border border-line bg-white p-4">
      <summary className="cursor-pointer font-semibold">Catalogue setup</summary>
      <p className="my-3 text-sm text-muted">Add missing starter sets once. Existing dishes are skipped. Edit prices, photos and portions in <Link href="/admin/items" className="underline">Items &amp; thalis</Link>.</p>
      <div className="flex flex-wrap gap-2">
        <Button disabled={busy} onClick={() => run(addMissing)}>Add missing dishes</Button>
        {covers > 0 && <Button variant="ghost" disabled={busy} onClick={() => run(transferCovers)}>Save {covers} original covers to catalogue</Button>}
        {repairs(items).map(spec => <Button key={spec.name} variant="ghost" disabled={busy} onClick={() => run(() => repair(spec))}>Fix thali portions for {spec.name}</Button>)}
      </div>
      <p role="status" className="mt-2 text-sm">{message}</p>
      <ErrorNote message={error} />
    </details>
  );
}
