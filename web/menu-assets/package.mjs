// Package the generated menu sheets into individually cacheable web assets.
import { createRequire } from "node:module";
import fs from "node:fs";
const require = createRequire(import.meta.url);
const sharp = require(require.resolve("sharp", { paths: [require.resolve("next/package.json")] }));

const { sheets } = JSON.parse(fs.readFileSync("menu-assets/seed.json", "utf8"));
async function pack() {
  fs.mkdirSync("public/brand", { recursive: true });
  const logo = sharp("menu-assets/mothers-den.png");
  await logo.clone().resize(320).webp({ quality: 95 }).toFile("public/brand/mothers-den.webp");
  await logo.clone().resize(96).png().toFile("public/brand/icon.png");
  fs.mkdirSync("public/dishes", { recursive: true });
  for (const [sheet, names] of Object.entries(sheets)) {
    const image = sharp(`menu-assets/${sheet}.png`);
    const { width, height } = await image.metadata();
    if (names.length === 1) {
      await image.resize(768).webp({ quality: 84 }).toFile(`public/dishes/${names[0]}.webp`);
      continue;
    }
    const tileHeight = Math.floor(height / Math.ceil(names.length / 2));
    const tileWidth = Math.floor(width / 2);
    for (const [i, name] of names.entries()) {
      await image.clone().extract({
        left: i % 2 * tileWidth + 5, top: Math.floor(i / 2) * tileHeight + 5,
        width: tileWidth - 10, height: tileHeight - 10,
      }).webp({ quality: 84 }).toFile(`public/dishes/${name}.webp`);
    }
  }
}
pack().catch(error => { console.error(error); process.exitCode = 1; });
