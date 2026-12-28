import { bindings, defineConfig } from "cf/config";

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

    // Files first: the asset server answers with dist/ (wrangler.config.ts) and
    // the caching and content types in public/_headers. The Worker's code runs
    // only for an address that isn't a file, which is a 404. No
    // `notFoundHandling`: Cloudflare would then answer the 404s itself, and
    // let a missing /_astro/ file be kept for a year.
    entrypoint: "./src/worker.ts",
    env: { ASSETS: bindings.assets() },
    assets: {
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
