const covers = new Set("biryani dal egg eggcurry goat jamun kasha masala pickle raita rice canb3 chicken gobi dum chapati".split(" "));

export function dishImage(key: string) {
  const dish = /^md27-([a-z0-9]+)(?:-0-[a-f0-9]+)?\.jpg$/.exec(key)?.[1];
  return dish && covers.has(dish) ? `/dishes/${dish}.webp` : `/media/${key}`;
}

export function dishDescription(text: string) {
  return text.replace(/\s*·?\s*Photo credits:\s*\/media\/md27-[\w-]+\.txt\s*$/i, "").trim();
}
