import type { MenuDay, Item } from "./types";

export function portionFor(item: Item, size?: string) {
  return item.sizes.find(option => option.size === size)?.portion ?? item.portion;
}

export function dishDescription(text: string) {
  return text.replace(/\s*·?\s*Photo credits:\s*\/media\/md27-[\w-]+\.txt\s*$/i, "").trim();
}

export function availableItem(day: MenuDay | undefined, id: string, size?: string) {
  if (!day?.open) return undefined;
  const item = day.items.find((i) => i.id === id);
  if (!item) return undefined;
  if (!item.sizes?.length) return size ? undefined : item;
  return item.sizes.some((option) => option.size === size) ? item : undefined;
}
