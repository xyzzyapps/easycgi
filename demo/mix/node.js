#!/usr/bin/env node
// mix/node — pick the longest wall message and brag about its length.
const fs = require("fs");
const path = require("path");
const root = process.env.DOCUMENT_ROOT || process.cwd();
const data = path.join(root, "data");
fs.mkdirSync(data, { recursive: true });
const wall = path.join(data, "wall.jsonl");
let longest = null;
if (fs.existsSync(wall)) {
  for (const line of fs.readFileSync(wall, "utf8").split(/\n/)) {
    try {
      const o = JSON.parse(line);
      const t = String(o.text || "");
      if (!longest || t.length > String(longest.text || "").length) longest = o;
    } catch (_) {}
  }
}
const text = longest
  ? `mix/node found longest msg from ${longest.from} (${String(longest.text).length} chars)`
  : "mix/node found empty wall";
const msg = {
  ts: new Date().toISOString(),
  from: "mix-node",
  text,
  path: process.env.PATH_INFO || "",
  folder: "mix",
  role: "longest",
};
fs.appendFileSync(wall, JSON.stringify(msg) + "\n");
process.stdout.write("Content-Type: text/html; charset=utf-8\r\n\r\n");
process.stdout.write(`<!DOCTYPE html><html><head><meta charset=utf-8>
<link rel=stylesheet href=/assets/style.css></head><body>
<p class=pill>mix · node · longest</p><h1>mix/node</h1>
<div class=card><pre>${text.replace(/</g, "&lt;")}</pre>
<p class=muted>Scans every line others wrote, then posts the winner.</p></div>
<p><a href="/mix/bash">bash next</a> · <a href="/mix/card">mix hub</a> · <a href="/">home</a></p>
</body></html>`);
