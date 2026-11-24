// Builds the consoles' pages into dist/: node build.mjs [nes] [snes]. Each
// console's emulator has to be built first, which the dev server
// (cmd/webserver) does; this bundles its page, from the same shell.

import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { build } from "esbuild";

/** Where each console's page goes, and the way back from it to the site's root */
const pages = { nes: { dir: "dist", root: "" }, snes: { dir: "dist/snes", root: "../" } };

const consoles = process.argv.length > 2 ? process.argv.slice(2) : Object.keys(pages);
rmSync("dist", { recursive: true, force: true });
for (const console of consoles) {
  const { dir, root } = pages[console];
  mkdirSync(dir, { recursive: true });
  await build({
    entryPoints: { main: `${console}/main.ts`, "audio-worklet": "shell/audio-worklet.ts" },
    bundle: true,
    format: "esm",
    target: "es2022",
    outdir: dir,
    sourcemap: true,
    logLevel: "warning",
  });
  writeFileSync(`${dir}/index.html`, readFileSync("index.html", "utf8").replaceAll("{{root}}", root));
}
cpSync("../images", "dist/images", { recursive: true, filter: (path) => !path.endsWith(".go") });
if (consoles.includes("snes")) {
  cpSync("../snes/web/pkg/snes_web_bg.wasm", "dist/snes/snes_web_bg.wasm");
}
