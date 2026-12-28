import { api } from "./api";
import type { Item } from "./types";

// Match only measured singles. A plated thali has its own gallery.
function dish(item: Item) {
  return item.kind === "item" ? /^(.+) · \d+(?:\.\d+)? (?:g|ml)$/i.exec(item.name)?.[1] : undefined;
}

export function photoChanges(items: Item[], source?: Item) {
  const sources = new Map<string, Item>();
  for (const item of source ? [source] : items) {
    const name = dish(item);
    if (name && item.active && item.photos.length && !sources.has(name)) sources.set(name, item);
  }
  return items.flatMap(item => {
    const name = dish(item);
    const from = name && sources.get(name);
    if (!from || (!source && item.photos.length) || item.photos.join() === from.photos.join()) return [];
    return [{ item, from }];
  });
}

export async function savePortionPhotos(changes: ReturnType<typeof photoChanges>) {
  const { items } = await api<{ items: Item[] }>("/admin/items");
  const latest = new Map(items.map(i => [i.id, i]));
  for (const { item, from } of changes) {
    for (const row of [item, from]) {
      const now = latest.get(row.id);
      if (!now || now.name !== row.name || now.active !== row.active || now.photos.join() !== row.photos.join()) {
        throw new Error("Catalogue changed. Review photos for " + row.name);
      }
    }
    await api(`/admin/items/${item.id}/photos`, { method: "PUT", body: { keys: from.photos } });
  }
}
