// Renders every flows/*.dot to flows/*.svg with Graphviz (WASM), recoloured for the proposal pages:
// black → currentColor, white background removed, so the graphs follow the page's light/dark theme.
import { instance } from "@viz-js/viz";
import { readdirSync, readFileSync, writeFileSync } from "node:fs";

const dir = process.argv[2];
const viz = await instance();
for (const f of readdirSync(dir).filter((n) => n.endsWith(".dot"))) {
  const src = readFileSync(`${dir}/${f}`, "utf8");
  const r = viz.render(src, { format: "svg" });
  if (r.status !== "success") {
    console.error(f, r.errors.map((e) => e.message).join("; "));
    process.exitCode = 1;
    continue;
  }
  let svg = r.output
    .replace(/<\?xml[^>]*>\s*/, "")
    .replace(/<!DOCTYPE[^>]*>\s*/, "")
    .replace(/<!--[\s\S]*?-->\s*/g, "")
    .replace(/<polygon fill="white" stroke="none"[^>]*>/, "")
    .replace(/(fill|stroke)="black"/g, '$1="currentColor"')
    .replace(/(fill|stroke)="#000000"/g, '$1="currentColor"')
    .replace(/<text /g, '<text fill="currentColor" ')
    .replace(/fill="currentColor" ([^>]*)fill="/g, '$1fill="')
    .replace(/<svg width="([\d.]+)pt" height="([\d.]+)pt"/, (m, w) => `<svg style="max-width:${Math.round(w * 1.33)}px" width="100%"`);
  writeFileSync(`${dir}/${f.replace(/\.dot$/, ".svg")}`, svg);
}
