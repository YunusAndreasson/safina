#!/usr/bin/env node
// `pnpm ship`: puts dist/ live on safina.run, the Cloudflare Worker named in
// cloudflare.config.ts, checks that the domain serves exactly this build, and
// rolls back to the previous version if it doesn't. CI runs it on every push to
// main (.github/workflows/deploy-site.yml), after `pnpm verify` has built
// dist/. Locally it uses cf's login; in CI, CLOUDFLARE_API_TOKEN and
// CLOUDFLARE_ACCOUNT_ID.
//
// `pnpm ship --dry-run`: everything except the upload. cf validates the
// upload, then Cloudflare's own asset server serves dist/ and the same checks
// run against it. That server comes from `wrangler dev`, because `cf dev`
// starts Astro's. Needs no login.
import { spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const DIST = path.join(ROOT, "dist");
const CONFIG = "cloudflare.config.ts";
const CF = path.join(ROOT, "node_modules/.bin/cf");
const CF_WRANGLER = path.join(ROOT, "node_modules/.bin/cf-wrangler");
const WRANGLER = path.join(ROOT, "node_modules/.bin/wrangler");
// Constants, never arguments: the one Worker this site may replace, and the
// one domain it serves.
const WORKER = "safina-site";
const DOMAIN = "safina.run";
// The code that answers a missing address, and the one binding it needs.
const ENTRYPOINT = "./src/worker.ts";
const ENV = { ASSETS: { type: "assets" } };
const LIVE = `https://${DOMAIN}`;
// How cf lists the custom domain among a deploy's targets.
const LIVE_TARGET = /^(https:\/\/)?safina\.run(\/?\*?| \(custom domain\))$/;

const args = process.argv.slice(2);
const dryRun = args.includes("--dry-run");
const unknown = args.filter((a) => a !== "--dry-run");

const log = (step, detail) => console.log(`[${step}] ${detail}`);
class ShipError extends Error {}
const fail = (message) => {
  throw new ShipError(message);
};
const sha = (bytes) => createHash("sha256").update(bytes).digest("hex");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const cf = (argv, opts = {}) => spawnSync(CF, argv, { cwd: ROOT, encoding: "utf8", stdio: ["ignore", "inherit", "inherit"], ...opts });

const plain = (value) => value !== null && typeof value === "object" && !Array.isArray(value) && typeof value.then !== "function";

async function load(file) {
  try {
    return (await import(pathToFileURL(path.join(ROOT, file)).href)).default;
  } catch (error) {
    return fail(`${file} doesn't load: ${String(error?.message ?? error).split("\n")[0]}`);
  }
}

/** cloudflare.config.ts as cf loads it, checked before anything uses it. */
async function guard() {
  const config = await load(CONFIG);
  // A function could answer cf with another name or domain than it answers here.
  if (!plain(config) || !plain(config.worker)) fail(`${CONFIG} must export one plain object with a plain \`worker\`, never a function or a promise.`);
  const { worker } = config;
  if (worker.name !== WORKER) fail(`${CONFIG} names "${worker.name}". Only ${WORKER} may ship from here.`);
  if (worker.entrypoint !== ENTRYPOINT || JSON.stringify(worker.env) !== JSON.stringify(ENV)) fail(`${CONFIG} must run ${ENTRYPOINT} with the files as its one binding, ASSETS. Any other code or binding needs a decision first.`);
  // Either would answer in the Worker's place, or run it for every file.
  if (!plain(worker.assets) || Object.keys(worker.assets).join() !== "htmlHandling") fail(`${CONFIG}'s \`assets\` may only set \`htmlHandling\`: with \`notFoundHandling\`, browsers keep a missing file as missing for a year.`);
  // A deploy without the domain would detach it; any other would claim one.
  if (JSON.stringify(worker.domains) !== JSON.stringify([DOMAIN])) fail(`${CONFIG} must attach exactly ${DOMAIN}, and nothing else.`);
  // The live domain is the only copy, so nothing else can be indexed or drift.
  if (worker.workersDev !== false || worker.previewUrls !== false) fail(`${CONFIG} must keep workers.dev and preview URLs off.`);
  // Routes, bindings and other Workers all come in as further keys.
  const known = ["name", "compatibilityDate", "entrypoint", "env", "assets", "domains", "workersDev", "previewUrls"];
  const extra = [...Object.keys(config).filter((key) => key !== "worker"), ...Object.keys(worker).filter((key) => !known.includes(key))];
  if (extra.length > 0) fail(`${CONFIG} also sets ${extra.join(", ")}. The site needs none of that; decide first, then allow it here.`);
  const build = await load("wrangler.config.ts");
  if (JSON.stringify(build) !== JSON.stringify({ assetsDirectory: "./dist", types: { generate: false } })) fail("wrangler.config.ts may only set `assetsDirectory` to ./dist and turn off `types`.");
  for (const name of ["index.html", "404.html", "_headers", "install.sh"]) {
    if (!fs.existsSync(path.join(DIST, name))) fail(`dist/${name} is missing. Run \`pnpm verify\` first, which builds dist/.`);
  }
  log("guard", `${CONFIG} names ${WORKER}, on ${DOMAIN} alone; dist/ is built`);
}

/** One file of each kind the checks below need, from this build. */
function samples() {
  const astro = fs.readdirSync(path.join(DIST, "_astro"));
  const js = astro.find((f) => f.endsWith(".js"));
  const cast = astro.find((f) => f.endsWith(".cast"));
  if (!js || !cast) fail("dist/_astro holds no script or no recording to check.");
  return { js: `/_astro/${js}`, cast: `/_astro/${cast}` };
}

const read = (route) => fs.readFileSync(path.join(DIST, route));

/** The served site against dist/. Returns problems (a failed deploy) and notes (worth knowing, not worth a rollback). */
async function check(origin, { remote }) {
  const problems = [];
  const notes = [];
  const { js, cast } = samples();
  const get = async (route) => {
    const res = await fetch(origin + route, { redirect: "manual", headers: { "accept-encoding": "gzip, br" } });
    return { res, body: Buffer.from(await res.arrayBuffer()) };
  };
  const expect = (ok, what) => {
    if (!ok) problems.push(what);
  };
  const robots = (res) => (res.headers.get("x-robots-tag") ?? "").includes("noindex");

  const home = await get("/");
  expect(home.res.status === 200, `/ answers ${home.res.status}`);
  expect(sha(home.body) === sha(read("index.html")), "/ is not this build's index.html");
  expect(!robots(home.res), "/ carries X-Robots-Tag: noindex, which keeps the live site out of search");

  // Never kept: the file can be there a second later, when a new version has spread.
  for (const route of ["/no-such-page", "/_astro/no-such-file.js"]) {
    const missing = await get(route);
    expect(missing.res.status === 404, `${route} answers ${missing.res.status}, not 404`);
    expect(sha(missing.body) === sha(read("404.html")), `${route} is not this build's 404.html`);
    expect(missing.res.headers.get("cache-control") === "no-store", `${route} may be kept as missing`);
  }

  const headers = await get("/_headers");
  expect(headers.res.status === 404, `/_headers is served (${headers.res.status})`);

  const script = await get(js);
  expect(script.res.status === 200 && sha(script.body) === sha(read(js)), `${js} is not this build's file`);
  expect((script.res.headers.get("cache-control") ?? "").includes("immutable"), `${js} isn't cached as immutable`);

  const recording = await get(cast);
  const type = recording.res.headers.get("content-type") ?? "";
  expect(recording.res.status === 200 && sha(recording.body) === sha(read(cast)), `${cast} is not this build's file`);
  expect(type.startsWith("text/plain"), `${cast} is served as "${type}", not text/plain`);
  if (remote && !recording.res.headers.get("content-encoding")) notes.push(`${cast} arrived uncompressed`);

  const installer = await get("/install.sh");
  const installerType = installer.res.headers.get("content-type") ?? "";
  expect(installer.res.status === 200 && sha(installer.body) === sha(read("install.sh")), "/install.sh is not this build's install script");
  expect(installerType.startsWith("text/plain"), `/install.sh is served as "${installerType}", not text/plain`);

  const card = await get("/og.jpg");
  expect(card.res.status === 200, `/og.jpg answers ${card.res.status}`);
  expect(!(card.res.headers.get("cache-control") ?? "").includes("immutable"), "/og.jpg, which keeps its name across builds, is cached as immutable");

  return { problems, notes };
}

/** A new version can take a few seconds to reach every location, so the checks retry until `wait` runs out. */
async function smoke(origin, { remote, wait }) {
  const deadline = Date.now() + wait;
  for (;;) {
    let result;
    try {
      result = await check(origin, { remote });
    } catch (error) {
      result = { problems: [`request failed: ${error.message}`], notes: [] };
    }
    if (result.problems.length === 0 || Date.now() >= deadline) return result;
    await sleep(3000);
  }
}

const freePort = () =>
  new Promise((resolve, reject) => {
    const server = net.createServer().once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    });
  });

/**
 * Bundles the Worker and puts it with dist/ in .cloudflare/output, where cf deploys
 * it from. `cf deploy` alone would run `astro build`, which makes no Worker without
 * Astro's Cloudflare adapter; cf-wrangler is what cf runs for a project without a
 * framework.
 */
function bundle() {
  const { status } = spawnSync(CF_WRANGLER, ["build"], { cwd: ROOT, stdio: "inherit" });
  if (status !== 0) fail("cf-wrangler build failed.");
}

/**
 * `cf deploy`, and cf's own record of what it did, or null if it failed.
 * cf shares wrangler's deploy code and writes that record to the file this
 * variable names, but its docs don't list the variable: rehearse() proves that
 * it still works before every upload.
 */
function deploy(argv, env = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "safina-ship-"));
  const output = path.join(dir, "out.ndjson");
  try {
    const result = cf(["deploy", "--prebuilt", ...argv], { env: { ...process.env, ...env, WRANGLER_OUTPUT_FILE_PATH: output } });
    if (result.status !== 0) return null;
    const lines = fs.existsSync(output) ? fs.readFileSync(output, "utf8").trim().split("\n").filter(Boolean) : [];
    return lines.map((line) => JSON.parse(line)).findLast((line) => line.type === "deploy") ?? {};
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

/** Bundles, then the deploy as a dry run, with a made-up token and an API address nobody answers on, so it can't upload even if the flag were ignored. */
function rehearse() {
  bundle();
  const plan = deploy(["--dry-run"], { CLOUDFLARE_API_BASE_URL: "http://127.0.0.1:9", CLOUDFLARE_API_TOKEN: "rehearsal", CLOUDFLARE_ACCOUNT_ID: "rehearsal" });
  if (!plan) fail("cf deploy --dry-run failed.");
  if (plan.worker_name !== WORKER) fail(`cf would deploy "${plan.worker_name}", not ${WORKER}. Look for a variable that overrides the name.`);
  log("rehearsal", "cf accepts the config and the files (dry run, nothing sent)");
}

async function dry() {
  rehearse();

  const port = await freePort();
  // The asset server matches _headers' host rules against this, so the local
  // run is checked as the live domain is served.
  const dev = spawn(WRANGLER, ["dev", "--experimental-new-config", "--ip", "127.0.0.1", "--port", String(port), "--local-upstream", DOMAIN, "--show-interactive-dev-session=false", "--log-level", "warn"], { cwd: ROOT, stdio: ["ignore", "inherit", "inherit"] });
  const origin = `http://127.0.0.1:${port}`;
  try {
    const deadline = Date.now() + 60_000;
    for (;;) {
      if (dev.exitCode !== null) fail(`The local asset server exited with ${dev.exitCode}.`);
      try {
        await fetch(origin);
        break;
      } catch {
        if (Date.now() > deadline) fail("The local asset server didn't answer within a minute.");
        await sleep(500);
      }
    }
    const { problems } = await smoke(origin, { remote: false, wait: 0 });
    if (problems.length > 0) fail(`The local asset server doesn't serve the build right:\n  ${problems.join("\n  ")}`);
    log("smoke", `${origin} (as ${DOMAIN}) serves this build: pages, 404, caching, recordings and install script as text, indexable`);
  } finally {
    dev.kill("SIGTERM");
  }
}

/** What's live now, to roll back to. null before the first deploy. */
function current() {
  const result = cf(["workers", "deployments", "list", "--worker", WORKER], { stdio: ["ignore", "pipe", "pipe"] });
  if (result.status !== 0) {
    if (/"code":\s*10007\b/.test(result.stdout + result.stderr)) return null;
    fail(`cf workers deployments list failed:\n${result.stderr || result.stdout}`);
  }
  // The newest deployment is the one that takes the traffic.
  const version = JSON.parse(result.stdout).deployments?.[0]?.versions?.find((v) => v.percentage === 100)?.version_id;
  if (!version) fail("The live deployment isn't one version at 100%, so there's no single version to roll back to. Look in the dashboard first.");
  return version;
}

/** cf has no rollback command: sending all traffic to an old version is what wrangler's did. */
const rollbackCommand = (version, reason) => [
  "workers", "deployments", "create", "--worker", WORKER,
  "--body", JSON.stringify({ strategy: "percentage", versions: [{ version_id: version, percentage: 100 }], annotations: { "workers/message": reason } }),
];

/** True only when Cloudflare's answer names that version, alone and at 100%. The answer isn't printed: it holds the account's email. */
function rollBack(version, reason) {
  const result = cf(rollbackCommand(version, reason), { stdio: ["ignore", "pipe", "inherit"] });
  if (result.status !== 0) return false;
  try {
    const { versions } = JSON.parse(result.stdout);
    return versions.length === 1 && versions[0].version_id === version && versions[0].percentage === 100;
  } catch {
    return false;
  }
}

function commit() {
  const run = (argv) => spawnSync("git", argv, { cwd: ROOT, encoding: "utf8" }).stdout?.trim() ?? "";
  const head = run(["rev-parse", "--short=12", "HEAD"]);
  const dirty = run(["status", "--porcelain", "--", "."]) !== "";
  return { head, dirty, subject: run(["log", "-1", "--format=%s"]) };
}

async function live() {
  rehearse();
  const previous = current();
  log("live", previous ? `${WORKER} serves version ${previous}` : `${WORKER} doesn't exist yet; this is its first deploy`);

  const { head, dirty, subject } = commit();
  const message = `${head}${dirty ? " plus uncommitted changes" : ""}: ${subject}`.slice(0, 100);
  const deployed = deploy(["--message", message]);
  if (!deployed) fail("cf deploy failed. Nothing can be assumed live; the previous version should still be serving.");
  if (!deployed.version_id) fail("cf deploy reported no version. Look at what safina.run serves before shipping again.");
  if (deployed.worker_name !== WORKER) fail(`cf deployed "${deployed.worker_name}", not ${WORKER}.`);
  const targets = deployed.targets ?? [];
  log("upload", `version ${deployed.version_id}, ${message}; targets ${targets.join(", ") || "none"}`);

  // A just-attached domain needs its DNS record and certificate, which can
  // take minutes; after that a version spreads in seconds.
  const wait = previous ? 180_000 : 900_000;
  const onlyLive = targets.length > 0 && targets.every((t) => LIVE_TARGET.test(t));
  const result = onlyLive ? await smoke(LIVE, { remote: true, wait }) : { problems: [`the deploy's targets aren't ${DOMAIN} alone: ${targets.join(", ") || "none"}`], notes: [] };
  if (result.problems.length > 0) {
    const lines = [`The new version fails at the edge:\n  ${result.problems.join("\n  ")}`];
    if (!previous) {
      lines.push(`There's no earlier version to roll back to, so it stays up. Fix the cause and ship again, or take ${DOMAIN} off the Worker in the dashboard.`);
    } else if (rollBack(previous, `ship: smoke failed on ${deployed.version_id}`)) {
      lines.push(`Rolled ${WORKER} back to ${previous}.`);
    } else {
      lines.push(`THE ROLLBACK FAILED. ${WORKER} may still serve the failed version. Run in site/: pnpm exec cf ${rollbackCommand(previous, "rollback by hand").map((arg) => (/^[\w-]+$/.test(arg) ? arg : `'${arg}'`)).join(" ")}`);
    }
    fail(lines.join("\n"));
  }
  for (const note of result.notes) log("note", note);
  log("smoke", `${LIVE} serves this build: pages, 404, caching, recordings and install script as text, indexable`);

  if (process.env.GITHUB_OUTPUT) fs.appendFileSync(process.env.GITHUB_OUTPUT, `url=${LIVE}\nversion=${deployed.version_id}\n`);
  if (process.env.GITHUB_STEP_SUMMARY) {
    fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY, `### Site deployed\n\n${LIVE}\n\nVersion \`${deployed.version_id}\`, from ${message}.${previous ? ` Replaced \`${previous}\`.` : ""}\n`);
  }
}

try {
  if (unknown.length > 0) fail(`Unknown argument: ${unknown.join(" ")}. The only option is --dry-run; the Worker comes from ${CONFIG}.`);
  await guard();
  await (dryRun ? dry() : live());
} catch (error) {
  if (!(error instanceof ShipError)) throw error;
  console.error(`\n${error.message}`);
  process.exit(1);
}
