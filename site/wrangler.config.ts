import { defineWranglerConfig } from "wrangler/experimental-config";

// How the Worker is built, and nothing else: cf has wrangler bundle it. What it is and
// where it runs is in cloudflare.config.ts.
export default defineWranglerConfig({
  assetsDirectory: "./dist",
  types: { generate: false },
});
