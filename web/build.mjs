// Builds the site into dist/: node build.mjs [nes] [snes]. That's the page to
// choose a console on, and each console's page, from the same shell, in a
// directory of its own. Each console's emulator has to be built first, which
// the dev server (cmd/webserver) does.

import { cpSync, rmSync } from "node:fs";
import { build } from "esbuild";

const consoles = process.argv.length > 2 ? process.argv.slice(2) : ["nes", "snes"];

const options = { bundle: true, format: "esm", target: "es2022", sourcemap: true, logLevel: "warning" };

rmSync("dist", { recursive: true, force: true });

await build({
  ...options,
  entryPoints: { main: "home/main.ts", intro: "home/intro.ts", page: "home/page.css" },
  outdir: "dist",
  minify: true, // three.js is big
  define: { BUILT: JSON.stringify(consoles) },
});
cpSync("home/index.html", "dist/index.html");
cpSync("home/credits.html", "dist/credits.html");
cpSync("models", "dist/models", { recursive: true });
cpSync("../images", "dist/images", { recursive: true, filter: (path) => !path.endsWith(".go") });

for (const console of consoles) {
  const outdir = `dist/${console}`;
  await build({
    ...options,
    entryPoints: { main: `${console}/main.ts`, "audio-worklet": "shell/audio-worklet.ts", page: "shell/page.css" },
    outdir,
  });
  cpSync("shell/index.html", `${outdir}/index.html`);
}
if (consoles.includes("snes")) {
  cpSync("../snes/web/pkg/snes_web_bg.wasm", "dist/snes/snes_web_bg.wasm");
}
