// Runs only for an address that isn't a file (cloudflare.config.ts) and answers with the
// 404 page. Every other request is the asset server's.
//
// Cloudflare can send the page without this, but with the caching public/_headers gives the
// address, so a browser that asks for a /_astro/ file while a new version spreads would
// keep it as missing for a year.
interface Env {
  ASSETS: { fetch(request: Request): Promise<Response> };
}

export default {
  async fetch({ method, url }: Request, env: Env): Promise<Response> {
    // By its own address the page is a 200, with the headers in public/_headers.
    const page = await env.ASSETS.fetch(new Request(new URL("/404", url), { method }));
    if (page.status !== 200) return page; // the 405 to anything but GET and HEAD
    const headers = new Headers(page.headers);
    headers.set("Cache-Control", "no-store");
    headers.delete("ETag");
    return new Response(page.body, { status: 404, headers });
  },
};
