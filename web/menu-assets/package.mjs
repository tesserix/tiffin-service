// Package the generated menu sheets into individually cacheable web assets.
import { createRequire } from "node:module";
import fs from "node:fs";
const require = createRequire(import.meta.url);
const sharp = require(require.resolve("sharp", { paths: [require.resolve("next/package.json")] }));

const sheets = {
  beans: ["rajma", "rajma-plate", "cholle", "cholle-plate"],
  lababdar: ["lababdar", "lababdar-plate"],
  vegPlates: ["gobi-plate", "mixveg-plate", "bhurji-plate", "mushroom-plate"],
  chickenPlates: ["chicken-plate", "chicken-mixed", "kasha-plate", "kasha-mixed"],
  eggPlates: ["egg-plate", "egg-mixed", "eggcurry-plate", "eggcurry-mixed"],
  specialPlates: ["goat-plate", "goat-mixed", "masala-plate", "masala-mixed"],
  paneerPlates: ["dum-plate", "kadai-plate", "matar-plate", "palak-plate"],
  vegetables: ["aloogobi", "mixveg", "bhurji", "mushroom"],
  mains: ["biryani", "dal", "egg", "eggcurry"],
  curries: ["goat", "jamun", "kasha", "masala"],
  sides: ["pickle", "raita", "rice", "canb3"],
  classics: ["chicken", "gobi", "dum"],
};
async function pack() {
  fs.mkdirSync("public/brand", { recursive: true });
  const logo = sharp("menu-assets/mothers-den.png");
  await logo.clone().resize(320).webp({ quality: 95 }).toFile("public/brand/mothers-den.webp");
  await logo.clone().resize(96).png().toFile("public/brand/icon.png");
  fs.mkdirSync("public/dishes", { recursive: true });
  for (const [sheet, names] of Object.entries(sheets)) {
    const image = sharp(`menu-assets/${sheet}.png`);
    const { width, height } = await image.metadata();
    const tileHeight = Math.floor(height / Math.ceil(names.length / 2));
    const tileWidth = Math.floor(width / 2);
    for (const [i, name] of names.entries()) {
      await image.clone().extract({
        left: i % 2 * tileWidth + 5, top: Math.floor(i / 2) * tileHeight + 5,
        width: tileWidth - 10, height: tileHeight - 10,
      }).webp({ quality: 84 }).toFile(`public/dishes/${name}.webp`);
    }
  }
  await sharp("menu-assets/phulka.png").resize(768).webp({ quality: 84 }).toFile("public/dishes/chapati.webp");
}
pack().catch(error => { console.error(error); process.exitCode = 1; });
