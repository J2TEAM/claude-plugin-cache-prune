import { defineConfig } from "cf/config";

// Assets-only Worker: `cf deploy ./dist` uploads the Astro build as static assets.
export default defineConfig({
  worker: {
    name: "claude-plugin-cache-prune",
    compatibilityDate: "2026-12-01",
    domains: ["prune.j2team.org"],
  },
});
