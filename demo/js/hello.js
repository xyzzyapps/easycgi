#!/usr/bin/env node
/**
 * Transformer — reads last wall message, posts an uppercased riff, lists who has visited.
 */
const fs = require("fs");
const path = require("path");

const root = process.env.DOCUMENT_ROOT || process.cwd();
const dataDir = path.join(root, "data");
const wall = path.join(dataDir, "wall.jsonl");
const visitsF = path.join(dataDir, "visits.json");
fs.mkdirSync(dataDir, { recursive: true });

function readLines() {
  if (!fs.existsSync(wall)) return [];
  return fs.readFileSync(wall, "utf8").split(/\r?\n/).filter(Boolean);
}

const lines = readLines();
let last = null;
for (let i = lines.length - 1; i >= 0; i--) {
  try {
    const o = JSON.parse(lines[i]);
    if (o.from && o.from !== "node") {
      last = o;
      break;
    }
  } catch (_) {}
}

const riff = last
  ? `Node uppercased ${last.from}: ${String(last.text || "").toUpperCase()}`
  : "Node found an empty wall — someone else go first";

const msg = {
  ts: new Date().toISOString().replace(/\.\d{3}Z$/, "Z"),
  from: "node",
  text: riff,
  path: process.env.PATH_INFO || "",
  role: "transformer",
  based_on: last ? last.from : null,
};
fs.appendFileSync(wall, JSON.stringify(msg) + "\n");

let visits = {};
if (fs.existsSync(visitsF)) {
  try {
    visits = JSON.parse(fs.readFileSync(visitsF, "utf8") || "{}");
  } catch (_) {}
}
visits.node = (visits.node || 0) + 1;
fs.writeFileSync(visitsF, JSON.stringify(visits, null, 2));

const who = Object.keys(visits)
  .sort()
  .map((k) => `<li><strong>${k}</strong>: ${visits[k]}</li>`)
  .join("");

process.stdout.write("Content-Type: text/html; charset=utf-8\r\n\r\n");
process.stdout.write(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>Node</title>
<link rel="stylesheet" href="/assets/style.css"></head><body>
<p class="pill">node · transformer</p>
<h1>Node riffed on the wall</h1>
<div class="card"><pre>${riff.replace(/</g, "&lt;")}</pre>
<p class="muted">Based on: ${last ? last.from : "(nobody)"}</p></div>
<div class="card"><h2 style="margin-top:0">Visit map</h2><ul>${who}</ul></div>
<p><a href="/board">ERB board</a> · <a href="/php/compose">PHP compose</a> · <a href="/">hub</a></p>
</body></html>`);
