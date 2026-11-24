import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
const files = [
  "/index.html",
  ...readdirSync("dist/assets").map((f) => "/assets/" + f),
];
const version = createHash("sha256")
  .update(readFileSync("dist/index.html"))
  .digest("hex");
writeFileSync(
  "dist/sw.js",
  `const cache='y-shell-${version}',files=${JSON.stringify(files)};
self.addEventListener('install',e=>e.waitUntil(caches.open(cache).then(c=>c.addAll(files))));
self.addEventListener('activate',e=>e.waitUntil((async()=>{for(const key of await caches.keys())if(key.startsWith('y-shell-')&&key!==cache)await caches.delete(key);await clients.claim()})()));
self.addEventListener('fetch',e=>{const url=new URL(e.request.url);if(url.origin!==location.origin||e.request.method!=='GET'||url.pathname.startsWith('/v1/'))return;
if(e.request.mode==='navigate')e.respondWith(caches.open(cache).then(c=>c.match('/index.html')));
else if(files.includes(url.pathname))e.respondWith(caches.open(cache).then(c=>c.match(url.pathname)));});`,
);
