"use client";
import { useState } from "react";
import { Button, ErrorNote } from "@/components/ui";
import { api } from "@/lib/api";
import { money } from "@/lib/format";
import type { Item } from "@/lib/types";

const choices = [
  { name: "Paneer Lababdar", image: "lababdar", source: "Aloo Gobi" },
  { name: "Rajma", image: "rajma", source: "Aloo Gobi" },
  { name: "Cholle Ki Sabji", image: "cholle", source: "Aloo Gobi" },
  { name: "Mix Veg Curry", image: "mixveg", source: "Aloo Gobi" },
  { name: "Paneer Bhurji", image: "bhurji", source: "Aloo Gobi" },
  { name: "Mushroom Curry", image: "mushroom", source: "Aloo Dum" },
];

const suffixes = [" · 150 g", " · 300 g", " · 450 g", " Thali"];

function templates(items: Item[], source: string) {
  return suffixes.map((suffix) => items.find((i) => i.active && i.name === source + suffix && i.price_cents > 0));
}

type Choice = typeof choices[number];

function needsRepair(plate: Item, source: string) {
  return plate.sizes.some(s => s.components.some(c => c.name?.startsWith(source + " · ")));
}

async function savePlate(path: string, plate: Item, items: Item[], { name, source }: Choice, ids: Map<string, string>) {
  for (const size of plate.sizes) {
    for (const part of size.components) {
      if (ids.has(part.item_id) || !part.name?.startsWith(source + " · ")) continue;
      const title = name + part.name.slice(source.length);
      const matches = items.filter(i => i.name === title);
      if (matches.length > 1 || (matches[0] && matches[0].kind !== "item")) {
        throw new Error("Check the component " + title + " in Items & thalis.");
      }
      const component = matches[0] ?? await api<Item>("/admin/items", { body: {
        name: title, description: "Thali component", kind: "item", active: false, price_cents: 0,
      } });
      ids.set(part.item_id, component.id);
    }
  }
  const sizes = plate.sizes.map(size => ({
    size: size.size, price_cents: size.price_cents,
    components: size.components.map(({ item_id, qty }) => ({ item_id: ids.get(item_id) ?? item_id, qty })),
  }));
  await api(path + "/sizes", { method: "PUT", body: { sizes } });
}

async function createSet(choice: Choice) {
  const { name, image, source } = choice;
  const { items } = await api<{ items: Item[] }>("/admin/items");
  const rows = templates(items, source);
  if (rows.some((i) => !i)) throw new Error("Check the original set and its prices first.");
  const ids = new Map<string, string>();
  for (const [index, row] of rows.entries()) {
    if (!row) continue;
    const title = name + suffixes[index];
    const existing = items.filter((item) => item.name === title);
    const match = existing[0];
    const plate = row.kind === "thali";
    const description = plate ? "With rice, chapatis, dal, salad and pickle" : "Home-style " + name.toLowerCase();
    const body = { name: title, description, kind: row.kind, price_cents: row.price_cents };
    if (existing.length > 1 || (match && (match.kind !== row.kind || match.price_cents !== row.price_cents ||
      (match.description !== description && !(plate && match.description === "With rice, two chapatis, dal, salad and pickle"))))) {
      throw new Error("Review the existing " + title + " in Items & thalis before continuing.");
    }
    const item = match ?? await api<Item>("/admin/items", { body: { ...body, active: false } });
    ids.set(row.id, item.id);
    const path = "/admin/items/" + item.id;
    if (match?.active) {
      if (plate && needsRepair(match, source)) await savePlate(path, match, items, choice, ids);
      continue;
    }
    if (!item.photos?.length) {
      const file = image + (plate ? "-plate" : "") + ".webp";
      const response = await fetch("/dishes/" + file);
      if (!response.ok) throw new Error("Could not load the dish photo. Please retry.");
      const form = new FormData();
      form.append("file", await response.blob(), file);
      await api(path + "/photos", { form });
    }
    if (plate && row.sizes.length) {
      await savePlate(path, row, items, choice, ids);
    }
    await api(path, { method: "PUT", body: { ...body, active: true } });
  }
}

export function VegetarianSets({ items, reload }: { items: Item[]; reload: () => void }) {
  const [busy, setBusy] = useState("");
  const [error, setError] = useState<string | null>(null);
  const pending = choices.filter(({ name, source }) => !suffixes.every((s) =>
    items.some(i => i.active && i.name === name + s && !needsRepair(i, source))));
  if (!pending.length) return null;
  const create = async (choice: typeof choices[number]) => {
    setBusy(choice.name);
    setError(null);
    try {
      await createSet(choice);
      reload();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  };
  return (
    <details className="rounded-xl border border-line bg-white p-4">
      <summary className="cursor-pointer font-semibold">Vegetarian sets</summary>
      <p className="my-3 text-sm text-muted">Create 150 g, 300 g and 450 g portions and a thali. Select dates separately to publish.</p>
      <ErrorNote message={error} />
      <div className="grid gap-4 sm:grid-cols-3">
        {pending.map((choice) => {
          const rows = templates(items, choice.source);
          const repair = items.some(i => i.name === choice.name + " Thali" && needsRepair(i, choice.source));
          return <div key={choice.name} className="space-y-2">
            <p className="text-sm">{choice.source} prices · {rows.map((i) => i ? money(i.price_cents) : "Missing").join(" / ")}</p>
            <Button variant="soft" disabled={!!busy || rows.some((i) => !i)} onClick={() => create(choice)}>
              {busy === choice.name ? "Saving…" : (repair ? "Fix thali portions for " : "Create ") + choice.name}
            </Button>
          </div>;
        })}
      </div>
    </details>
  );
}
