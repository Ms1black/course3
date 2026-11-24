import { defineConfig } from "vite";
import { readFileSync } from "node:fs";
const https =
  process.env.WEB_CERT && process.env.WEB_KEY
    ? {
        cert: readFileSync(process.env.WEB_CERT),
        key: readFileSync(process.env.WEB_KEY),
      }
    : undefined;
const server = {
  host: "127.0.0.1",
  port: 8443,
  strictPort: true,
  https,
  proxy: { "/v1": "http://127.0.0.1:8080" },
};
export default defineConfig({ server, preview: server });
