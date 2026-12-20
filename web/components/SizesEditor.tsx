"use client";
import { useState } from "react";
import { api } from "@/lib/api";
import { money, sizeName } from "@/lib/format";
import type { Item, ItemSize } from "@/lib/types";
import { Select } from "@/components/Select";
import { Button, ErrorNote, inputCls } from "@/components/ui";

const SIZES = ["small", "medium", "large"] as const;
type Row = { item_id: string; qty: number };
type Draft = Record<string, { on: boolean; price: string; rows: Row[] }>;

const toDraft = (sizes: ItemSize[]): Draft =>
  Object.fromEntries(SIZES.map((s) => {
    const z = sizes.find((x) => x.size === s);
    return [s, { on: !!z, price: z ? (z.price_cents / 100).toFixed(2) : "", rows: z ? z.components.map((c) => ({ item_id: c.item_id, qty: c.qty })) : [] }];
  }));

export function SizesEditor({ item, singles, onChanged }: { item: Item; singles: Item[]; onChanged: () => void }) {
  const [draft, setDraft] = useState<Draft>(() => toDraft(item.sizes));
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const options = singles.map((s) => ({ value: s.id, label: s.name, hint: money(s.price_cents) }));
  const patch = (size: string, next: Partial<Draft[string]>) => { setSaved(false); setDraft({ ...draft, [size]: { ...draft[size], ...next } }); };

  const save = async () => {
    setError(null);
    const sizes = SIZES.filter((s) => draft[s].on).map((s) => ({
      size: s, price_cents: Math.round(parseFloat(draft[s].price) * 100), components: draft[s].rows.filter((r) => r.item_id),
    }));
    if (sizes.some((z) => Number.isNaN(z.price_cents))) return setError("Enter a price for each size you offer, like 14.50");
    try {
      await api(`/admin/items/${item.id}/sizes`, { method: "PUT", body: { sizes } });
      setSaved(true);
      onChanged();
    } catch (e) {
      setError((e as Error).message);
    }
  };

  return (
    <div className="space-y-3">
      <div><span className="text-sm font-medium">Sizes and what is in them</span><p className="text-sm text-muted">Turn on the sizes you sell, set a price, and list the items with a quantity for each.</p></div>
      {SIZES.map((s) => {
        const d = draft[s];
        return (
          <fieldset key={s} className="rounded-md border border-line p-3">
            <div className="flex items-center justify-between gap-3">
              <label className="flex items-center gap-2 font-medium"><input type="checkbox" className="h-4 w-4 accent-[#1f4d3a]" checked={d.on} onChange={(e) => patch(s, { on: e.target.checked, rows: e.target.checked && d.rows.length === 0 ? [{ item_id: "", qty: 1 }] : d.rows })} />{sizeName(s)}</label>
              {d.on && <input className={`${inputCls} w-28! shrink-0 py-1.5`} inputMode="decimal" placeholder="Price" aria-label={`${sizeName(s)} price`} value={d.price} onChange={(e) => patch(s, { price: e.target.value })} />}
            </div>
            {d.on && (
              <div className="mt-3 space-y-2">
                {d.rows.map((r, n) => (
                  <div key={n} className="flex items-center gap-2">
                    <div className="min-w-0 flex-1"><Select label="Item" placeholder="Choose an item" value={r.item_id} options={options.filter((o) => o.value === r.item_id || !d.rows.some((x) => x.item_id === o.value))}
                      onChange={(v) => patch(s, { rows: d.rows.map((x, i) => (i === n ? { ...x, item_id: v } : x)) })} /></div>
                    <input className={`${inputCls} w-16! shrink-0 py-1.5 text-center`} inputMode="numeric" aria-label="Quantity" value={r.qty}
                      onChange={(e) => patch(s, { rows: d.rows.map((x, i) => (i === n ? { ...x, qty: Math.min(20, Number(e.target.value.replace(/\D/g, "")) || 0) } : x)) })} />
                    <button type="button" aria-label="Remove item" onClick={() => patch(s, { rows: d.rows.filter((_, i) => i !== n) })} className="px-2 text-lg text-muted hover:text-chili">×</button>
                  </div>
                ))}
                <Button size="sm" variant="ghost" onClick={() => patch(s, { rows: [...d.rows, { item_id: "", qty: 1 }] })}>+ Add item</Button>
              </div>
            )}
          </fieldset>
        );
      })}
      <ErrorNote message={error} />
      <div className="flex items-center justify-end gap-3">{saved && <span className="text-sm text-brand">Sizes saved</span>}<Button size="sm" onClick={save}>Save sizes</Button></div>
    </div>
  );
}
