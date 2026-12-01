// @ts-check
import { defineConfig } from "astro/config";

export default defineConfig({
  // The public URL, used for canonical and hreflang links.
  site: "https://prune.j2team.org",
  i18n: {
    defaultLocale: "en",
    locales: ["en", "vi"],
    routing: {
      prefixDefaultLocale: false,
    },
  },
});
