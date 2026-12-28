import type { MenuDay, Item } from "./types";

export function portionFor(item: Item, size?: string) {
  return item.sizes.find(option => option.size === size)?.portion ?? item.portion;
}

const covers = new Set("biryani dal egg eggcurry goat jamun kasha masala pickle raita rice canb3 chicken gobi dum chapati".split(" "));

const plates = new Map(Object.entries({
  "Aloo Gobi": "gobi", "Aloo Dum": "dum", "Chicken Curry": "chicken", "Chicken Kasha": "kasha",
  "Chicken Masala": "masala", "Special Goat Curry": "goat", "Egg Masala": "egg", "Egg Curry": "eggcurry",
  "Kadai Paneer": "kadai", "Matar Paneer": "matar", "Palak Paneer": "palak",
  "Mix Veg Curry": "mixveg", "Paneer Bhurji": "bhurji", "Mushroom Curry": "mushroom",
}));

export function dishImage(key: string, name = "") {
  const thali = /^(.+?)( Mixed)? Thali$/.exec(name);
  if (thali && key.startsWith("md27-")) {
    const plate = plates.get(thali[1]);
    if (plate && (!thali[2] || ["chicken", "kasha", "masala", "goat", "egg", "eggcurry"].includes(plate))) {
      return `/dishes/${plate}-${thali[2] ? "mixed" : "plate"}.webp`;
    }
  }
  const dish = /^md27-([a-z0-9]+)(?:-0-[a-f0-9]+)?\.jpg$/.exec(key)?.[1];
  return dish && covers.has(dish) ? `/dishes/${dish}.webp` : `/media/${key}`;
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
