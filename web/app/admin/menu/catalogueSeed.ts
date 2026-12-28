import { api } from "@/lib/api";
import type { Item } from "@/lib/types";
import seed from "@/menu-assets/seed.json";

type SetSpec = typeof seed.sets[number];
const listItems = async () => (await api<{ items: Item[] }>("/admin/items")).items;
const path = (item: Item) => "/admin/items/" + item.id;

async function upload(item: Item, asset: string) {
  const file = asset + ".webp";
  const response = await fetch("/dishes/" + file);
  if (!response.ok) throw new Error("Image unavailable for " + item.name);
  const form = new FormData();
  form.append("file", await response.blob(), file);
  return api<{ photo_key: string }>(path(item) + "/photos", { form });
}

function belongsTo(title: string, name: string) {
  return title === name + " Thali" || title.startsWith(name + " · ");
}

// Preserve the sides and their quantities. Only the main curry changes.
async function saveSizes(target: Item, plate: Item, items: Item[], { source, name }: SetSpec, ids: Map<string, string>) {
  for (const { components } of plate.sizes) {
    for (const part of components) {
      if (ids.has(part.item_id) || !part.name?.startsWith(source + " · ")) continue;
      const title = name + part.name.slice(source.length);
      const matches = items.filter(i => i.name === title);
      if (matches.length > 1 || (matches[0] && matches[0].kind !== "item")) throw new Error("Review " + title);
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
  await api(path(target) + "/sizes", { method: "PUT", body: { sizes } });
}

// Never reconcile existing dishes. Only IDs created by this import receive writes.
export async function addMissing(report: (status: string) => void) {
  let added = 0;
  for (const spec of seed.sets) {
    const { name, image, source } = spec;
    const items = await listItems();
    const base = name.toLowerCase();
    if (items.some(i => i.name.toLowerCase().startsWith(base + " · ") ||
      i.name.toLowerCase() === base + " thali")) continue;
    const rows = items.filter(i => i.active && belongsTo(i.name, source));
    const plate = rows.find(i => i.kind === "thali");
    if (!plate || rows.length < 2 || rows.some(i => i.price_cents <= 0)) continue;
    const ids = new Map<string, string>();
    report("Adding " + name);
    for (const row of [...rows.filter(i => i.kind === "item"), plate]) {
      const thali = row.kind === "thali";
      const body = {
        name: name + row.name.slice(source.length), kind: row.kind, price_cents: row.price_cents,
        description: thali ? "With rice, chapatis, dal, salad and pickle" : "Home-style " + name.toLowerCase(),
      };
      const item = await api<Item>("/admin/items", { body: { ...body, active: false } });
      ids.set(row.id, item.id);
      await upload(item, image + (thali ? "-plate" : ""));
      if (thali && row.sizes.length) await saveSizes(item, row, items, spec, ids);
      await api(path(item), { method: "PUT", body: { ...body, active: true } });
    }
    added++;
  }
  return "Import complete. " + added + " sets added.";
}

export function repairs(items: Item[]) {
  return seed.sets.filter(({ name, source }) => items.some(i => i.name === name + " Thali" &&
    i.sizes.some(s => s.components.some(c => c.name?.startsWith(source + " · ")))));
}

export async function repair(spec: SetSpec) {
  const items = await listItems();
  const plate = items.find(i => i.name === spec.name + " Thali");
  if (!plate || !repairs(items).includes(spec)) throw new Error("Refresh to check the current portions.");
  await saveSizes(plate, plate, items, spec, new Map());
  return spec.name + " portions corrected.";
}

function originalCover(item: Item) {
  if (!item.photo_key?.startsWith(seed.legacyPrefix) || item.photos.some(k => !k.startsWith(seed.legacyPrefix))) return;
  const plates: Record<string, string> = seed.plates;
  if (Object.hasOwn(plates, item.name)) return plates[item.name];
  const code = item.photo_key.slice(seed.legacyPrefix.length).split(/[.-]/)[0];
  if (seed.covers.includes(code)) return code;
}

export function legacyItems(items: Item[]) {
  return items.filter(i => originalCover(i) && i.photos.length < 5);
}

// Explicit one-time photo transfer, separate from inserting missing dishes.
export async function transferCovers(report: (status: string) => void) {
  const rows = legacyItems(await listItems());
  for (const [index, item] of rows.entries()) {
    report(`Saving cover ${index + 1} of ${rows.length} · ${item.name}`);
    const { photo_key } = await upload(item, originalCover(item)!);
    const latest = (await listItems()).find(i => i.id === item.id);
    if (!latest || latest.photos.length !== item.photos.length + 1 || latest.photos.at(-1) !== photo_key ||
      item.photos.some((key, i) => key !== latest.photos[i])) throw new Error("Review photos for " + item.name);
    await api(path(item) + "/photos", { method: "PUT", body: { keys: [photo_key, ...item.photos] } });
  }
  return rows.length + " covers saved.";
}
