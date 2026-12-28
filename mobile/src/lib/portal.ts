import type { MenuDay, Item, User } from "./types";

export function staffAreas(user: User | null) {
  const areas: ("Kitchen" | "Deliveries")[] = [];
  if (user?.is_admin || user?.is_chef) areas.push("Kitchen");
  if (user?.is_admin || user?.is_driver) areas.push("Deliveries");
  return areas;
}

export function workActions(status: string, last: {action: string; actor: string} | undefined, id: string) {
  if (!["accepted", "preparing"].includes(status)) return [];
  if (!last || last.action === "release") return ["claim"];
  return last.action === "claim" && last.actor === id ? ["release", "finish"] : [];
}

export const callbackURI = "app.tesserix.tiffin://callback";
export function callbackCode(raw: string, state: string) {
  const url = new URL(raw);
  const code = url.searchParams.get("code");
  if (!state || !raw.startsWith(callbackURI + "?") || !code || url.searchParams.has("error") ||
      url.searchParams.get("state") !== state || url.searchParams.getAll("state").length !== 1) {
    throw new Error("Sign-in could not be verified. Try again.");
  }
  return code;
}

export function parseItem(key: string) {
  const [item_id, size] = key.split("@");
  return size ? {item_id, size} : {item_id};
}

export function matchesDish(item: Item, query: string) {
  return [item.name, item.description].some(text => text?.toLowerCase().includes(query.trim().toLowerCase()));
}

export function mealPrice(item: Item, size?: string) {
  return item.sizes?.find(option => option.size === size)?.price_cents ?? item.price_cents;
}

export function availableItem(day: MenuDay | undefined, id: string, size?: string) {
  if (!day?.open) return undefined;
  const item = day.items.find((i) => i.id === id);
  if (!item) return undefined;
  if (!item.sizes?.length) return size ? undefined : item;
  return item.sizes.some((option) => option.size === size) ? item : undefined;
}
