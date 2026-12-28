import { defineConfig } from "cf/config";

// A plain object, never a function: scripts/ship.mjs has to see the one config
// that ships, and it refuses any setting it doesn't know.
export default defineConfig({
  worker: {
    // The one Worker this site ships to. scripts/ship.mjs refuses any other
    // name, so a copied config can't overwrite another Worker on the account
    // (openarabic.io's live Worker shares it).
    name: "safina-site",

    // No newer than the workerd that wrangler installs, or the local check
    // (`pnpm ship:dry`) won't start.
    compatibilityDate: "2026-10-23",

    // Static files only: no `entrypoint`, so no Worker code runs and every
    // request is the asset server's. ship.mjs names the folder, ./dist.
    // public/_headers sets caching and content types.
    assets: {
      notFoundHandling: "404-page",
      // astro.config.mjs `trailingSlash: "never"`.
      htmlHandling: "drop-trailing-slash",
    },

    // safina.run, bought through Cloudflare Registrar on 2026-11-08, is the
    // site's one address. Keep this line: a deploy without it could detach
    // the domain. Add no other domain or route; ship.mjs refuses both.
    domains: ["safina.run"],
    // No second copy on workers.dev or preview URLs: every deploy is checked
    // on the live domain.
    workersDev: false,
    previewUrls: false,
  },
});
