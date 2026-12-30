// Page smoke test (S2–S5): headless Chrome against a running ./app dev with the plugin on and
// templates published. Opt-in: run it by hand; `node --test` does not pick it up.
//
//   MD_E2E_PREVIEW_TOKEN=<customizer_preview_token> node storefront/e2e/smoke.mjs
//
// Env: MD_E2E_BASE_URL (default http://localhost:8080), MD_E2E_CHROME (default google-chrome).
// It drives the DevTools protocol over Node's built-in WebSocket: no npm, no driver to install.
import { spawn } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { encodePNG } from "./png.mjs";
import { copy } from "../js/copy.pl.js";

const base = (process.env.MD_E2E_BASE_URL ?? "http://localhost:8080").replace(/\/$/, "");
const token = process.env.MD_E2E_PREVIEW_TOKEN ?? "";
const chromeBin = process.env.MD_E2E_CHROME ?? "google-chrome";
const STEP_MS = 30_000;
// An entry of the starter blocked-words list (plugins/metaldogs/domain/blocked_words.txt).
const BLOCKED_NAME = readFileSync(new URL("../../plugins/metaldogs/domain/blocked_words.txt", import.meta.url), "utf8")
  .split("\n")
  .map((l) => l.trim())
  .find((l) => l !== "" && !l.startsWith("#") && !l.includes(" "));

if (token === "") {
  console.error("smoke: set MD_E2E_PREVIEW_TOKEN to plugins.metaldogs.customizer_preview_token");
  process.exit(1);
}

const dir = mkdtempSync(join(tmpdir(), "md-e2e-"));
const profile = join(dir, "profile");
const photos = {
  big: join(dir, "big.png"), // 3000×2000: goes through the in-browser shrink
  small: join(dir, "small.png"), // 512×512: sent as is
};
writeFileSync(photos.big, encodePNG(3000, 2000));
writeFileSync(photos.small, encodePNG(512, 512));

const chrome = spawn(
  chromeBin,
  [
    "--headless=new",
    "--remote-debugging-port=0",
    `--user-data-dir=${profile}`,
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-gpu",
    "about:blank",
  ],
  { stdio: "ignore" },
);

async function devtoolsURL() {
  const file = join(profile, "DevToolsActivePort");
  for (let i = 0; i < 100; i++) {
    if (existsSync(file)) {
      const [port, path] = readFileSync(file, "utf8").split("\n");
      if (port && path) return `ws://127.0.0.1:${port}${path}`;
    }
    await sleep(100);
  }
  throw new Error("Chrome did not start (no DevToolsActivePort)");
}

// A minimal CDP client: one browser socket, commands routed by sessionId.
function connect(url) {
  const ws = new WebSocket(url);
  let nextId = 1;
  const pending = new Map();
  const listeners = [];
  ws.addEventListener("message", (e) => {
    const msg = JSON.parse(e.data);
    if (msg.id && pending.has(msg.id)) {
      const { resolve, reject } = pending.get(msg.id);
      pending.delete(msg.id);
      if (msg.error) reject(new Error(`${msg.error.message} (${msg.error.code})`));
      else resolve(msg.result);
      return;
    }
    for (const fn of listeners) fn(msg);
  });
  const opened = new Promise((resolve, reject) => {
    ws.addEventListener("open", resolve, { once: true });
    ws.addEventListener("error", () => reject(new Error("devtools socket failed")), { once: true });
  });
  return {
    opened,
    send(method, params = {}, sessionId) {
      const id = nextId++;
      ws.send(JSON.stringify({ id, method, params, sessionId }));
      return new Promise((resolve, reject) => pending.set(id, { resolve, reject }));
    },
    on: (fn) => listeners.push(fn),
    close: () => ws.close(),
  };
}

const problems = [];
// Requests held by Fetch.enable, in order (see fillAndSave's checkLocked).
const heldRequests = [];
async function held(ms = 10_000) {
  const until = Date.now() + ms;
  while (heldRequests.length === 0) {
    if (Date.now() > until) throw new Error("timed out waiting for the upload request");
    await sleep(50);
  }
  return heldRequests.shift();
}
let cdp;
let session;
const send = (method, params) => cdp.send(method, params, session);

async function evaluate(expression) {
  const r = await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
  if (r.exceptionDetails) throw new Error(`page threw: ${r.exceptionDetails.exception?.description ?? r.exceptionDetails.text}`);
  return r.result.value;
}

async function waitFor(what, expression, ms = STEP_MS) {
  const until = Date.now() + ms;
  while (Date.now() < until) {
    if (await evaluate(`Boolean(${expression})`)) return;
    await sleep(100);
  }
  const status = await evaluate(`[document.querySelector(".form-status")?.textContent ?? "", document.querySelector("#progress") ? "progress shown" : "", document.querySelector(".form-body")?.disabled ? "form locked" : ""].filter(Boolean).join("; ")`);
  throw new Error(`timed out waiting for ${what}${status ? ` (form status: ${status})` : ""}`);
}

const click = (selector) => evaluate(`(() => { const n = document.querySelector(${JSON.stringify(selector)}); if (!n) throw new Error("missing ${selector}"); n.click(); })()`);

async function setFile(selector, path) {
  const { root } = await send("DOM.getDocument", {});
  const { nodeId } = await send("DOM.querySelector", { nodeId: root.nodeId, selector });
  if (!nodeId) throw new Error(`missing ${selector}`);
  await send("DOM.setFileInputFiles", { nodeId, files: [path] });
}

// MD_E2E_SCREENSHOTS=<dir> keeps full-page PNGs of the steps, for a look by eye.
const shotsDir = process.env.MD_E2E_SCREENSHOTS ?? "";
async function screenshot(name) {
  if (shotsDir === "") return;
  const { data } = await send("Page.captureScreenshot", { format: "png", captureBeyondViewport: true });
  writeFileSync(join(shotsDir, `${name}.png`), Buffer.from(data, "base64"));
}

// fillAndSave fills the form of the chosen template and saves it with the given photo.
async function fillAndSave(photo, { name = "Burek", expectSaved = true, checkLocked = false, dropAnswer = false } = {}) {
  await waitFor("the design form", `document.querySelector("#design-form")`);
  await evaluate(`(() => {
    const set = (input, value) => { input.value = value; input.dispatchEvent(new Event("input", { bubbles: true })); };
    const name = document.querySelector("#field-dog_name");
    if (!name) throw new Error("missing dog name field");
    set(name, ${JSON.stringify(name)});
    const sel = document.querySelector("select#field-bottom_title");
    if (sel) {
      sel.value = sel.options[1].value;
      sel.dispatchEvent(new Event("change", { bubbles: true }));
    } else {
      const t = document.querySelector("#field-bottom_title");
      if (t) set(t, "Kult Ciemnej Budy");
    }
  })()`);
  // Remember the shown preview in the page, then wait for this photo's preview, not one left
  // from an earlier step.
  await evaluate(`window.mdSmokeBefore = document.querySelector(".photo-preview")?.getAttribute("src") ?? ""`);
  await setFile("#photo-gallery", photo);
  await waitFor(
    "the photo preview",
    `(() => { const src = document.querySelector(".photo-preview:not([hidden])")?.getAttribute("src") ?? ""; return src.startsWith("data:image/") && src !== window.mdSmokeBefore; })()`,
  );
  await screenshot(expectSaved ? "form-filled" : "form-blocked-before");
  if (checkLocked) {
    // Hold the upload request: the form must stay locked until the save ends, or a photo or
    // text changed meanwhile would not be the one saved.
    await send("Fetch.enable", { patterns: [{ urlPattern: "*/api/customizer/uploads*", requestStage: "Request" }] });
  }
  if (dropAnswer) {
    // Hold the create response: the server has committed the design. Read its id, then cut the
    // connection, as a phone losing signal would. The customer saves again and must get that
    // same design back (C3b), not a second one.
    await send("Fetch.enable", { patterns: [{ urlPattern: "*/api/customizer/designs", requestStage: "Response" }] });
  }
  await click("#design-form button[type=submit]");
  if (dropAnswer) {
    const requestId = await held();
    const { body, base64Encoded } = await send("Fetch.getResponseBody", { requestId });
    const lost = JSON.parse(base64Encoded ? Buffer.from(body, "base64").toString("utf8") : body);
    await send("Fetch.failRequest", { requestId, errorReason: "ConnectionReset" });
    await send("Fetch.disable", {});
    await waitFor("the no-connection message", `document.querySelector(".form-status")?.textContent !== "" && !document.querySelector("#save-design").disabled`);
    await click("#design-form button[type=submit]");
    await waitFor("the progress after the retry", `document.querySelector("#progress")`);
    const saved = await evaluate(`JSON.parse(sessionStorage.getItem("metaldogs.design.v1") ?? "null")`);
    if (saved?.designId !== lost.id) throw new Error(`retry saved ${saved?.designId}, want the design whose answer was lost (${lost.id})`);
    return saved;
  }
  if (checkLocked) {
    const requestId = await held();
    // Browsing another genre mid-save redraws the gallery: its buttons must come back disabled.
    const switched = await evaluate(`(() => { const b = [...document.querySelectorAll("#genres button")].find((x) => x.getAttribute("aria-pressed") !== "true"); if (!b) return false; b.click(); return true; })()`);
    if (switched !== true) throw new Error("smoke needs a second genre to check the lock after a gallery redraw");
    await waitFor("the form locked while saving", `["#field-dog_name", "#photo-gallery", "#photo-camera", "#change"].every((q) => document.querySelector(q)?.matches(":disabled")) && ((g) => g.length > 0 && g.every((b) => b.disabled))([...document.querySelectorAll("#gallery button")])`, 5_000);
    await send("Fetch.continueRequest", { requestId });
    await send("Fetch.disable", {});
  }
  if (!expectSaved) return null;
  await waitFor("the progress view", `document.querySelector("#progress")`);
  const saved = await evaluate(`JSON.parse(sessionStorage.getItem("metaldogs.design.v1") ?? "null")`);
  if (!saved?.designId || !saved?.ownerToken) throw new Error("no saved design in sessionStorage");
  return saved;
}

async function run() {
  cdp = connect(await devtoolsURL());
  await cdp.opened;
  const { targetId } = await cdp.send("Target.createTarget", { url: "about:blank" });
  ({ sessionId: session } = await cdp.send("Target.attachToTarget", { targetId, flatten: true }));
  cdp.on((msg) => {
    if (msg.sessionId !== session) return;
    if (msg.method === "Fetch.requestPaused") heldRequests.push(msg.params.requestId);
    if (msg.method === "Runtime.exceptionThrown") problems.push(`exception: ${msg.params.exceptionDetails.exception?.description ?? msg.params.exceptionDetails.text}`);
    if (msg.method === "Runtime.consoleAPICalled" && msg.params.type === "error") {
      problems.push(`console.error: ${msg.params.args.map((a) => a.value ?? a.description).join(" ")}`);
    }
    // CSP violations and failed loads are reported as log entries.
    if (msg.method === "Log.entryAdded" && msg.params.entry.level === "error") {
      const e = msg.params.entry;
      // The blocked-name step expects one 422 from create-design; Chrome logs it as an error.
      // The lost-answer step cuts one create-design response on purpose, and the mid-job reload
      // cuts one job poll.
      const savePath = e.url?.endsWith("/api/customizer/designs");
      const pollPath = e.url?.includes("/api/customizer/generation-jobs/");
      // The core cart page (S5 step) asks for /favicon.ico, which the default theme does not have.
      const favicon = e.url?.endsWith("/favicon.ico") && e.text.includes("404");
      const expected =
        favicon ||
        (e.source === "network" && ((savePath && (e.text.includes("422") || e.text.includes("ERR_CONNECTION_RESET"))) || (pollPath && e.text.includes("ERR_CONNECTION_RESET"))));
      if (!expected) problems.push(`log: ${e.text}${e.url ? ` (${e.url})` : ""}`);
    }
  });
  await send("Runtime.enable");
  await send("Log.enable");
  await send("Page.enable");
  await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 3, mobile: true });

  await send("Page.navigate", { url: `${base}/customize?preview=${encodeURIComponent(token)}` });
  await waitFor("the genre buttons", `document.querySelector("#genres button")`);
  await click("#genres button");
  await waitFor("a template card", `document.querySelector("#gallery button[data-template]")`);
  await click("#gallery button[data-template]");

  // Saving with nothing filled in shows field errors and sends nothing.
  await waitFor("the design form", `document.querySelector("#design-form")`);
  await click("#design-form button[type=submit]");
  await waitFor("field errors", `document.querySelector("#design-form [aria-invalid=true]")`);
  await screenshot("form-empty-errors");

  // A name the server refuses (blocked words are checked there only) shows at the name field.
  await fillAndSave(photos.small, { name: BLOCKED_NAME, expectSaved: false });
  await waitFor("the blocked-word error at the name", `document.querySelector("#field-dog_name[aria-invalid=true]") && !document.querySelector("#field-dog_name-error").hidden`);
  await screenshot("form-blocked-word");

  const first = await fillAndSave(photos.big, { checkLocked: true });
  console.log(`smoke: saved design ${first.designId} (3000×2000 photo, shrunk in the browser)`);

  // Reload in the middle of generation: hold the first job poll, drop it, reload. The page must
  // resume the same job (S3), not start another attempt. Wait before the reload: one page load
  // is about a dozen requests, and the local .env rate limit (10/s, burst 20 per IP) would
  // refuse a reload this soon with 429; a person does not reload that fast.
  await send("Fetch.enable", { patterns: [{ urlPattern: "*/api/customizer/generation-jobs/*", requestStage: "Request" }] });
  const firstPoll = await held(15_000);
  await screenshot("generating");
  const remaining = () => evaluate(`fetch("/api/customizer/designs/" + ${JSON.stringify(first.designId)}, { headers: { Authorization: "Bearer " + ${JSON.stringify(first.ownerToken)} } }).then((r) => r.json()).then((d) => d.generation_attempts_remaining)`);
  const before = await remaining();
  await send("Fetch.failRequest", { requestId: firstPoll, errorReason: "ConnectionReset" });
  await send("Fetch.disable", {});
  await sleep(3000);
  await send("Page.reload", {});
  await waitFor("the ready view after reload", `document.querySelector("#progress-heading")?.textContent === ${JSON.stringify(copy.genReadyHeading)}`, 60_000);
  await screenshot("ready");
  const after = await remaining();
  if (typeof before !== "number" || after !== before) throw new Error(`the reload spent another attempt: ${before} left before, ${after} after`);
  console.log("smoke: generation finished after a reload mid-job, on one attempt");

  // S4: both pictures load (the CSP lets the preview links in), approve asks first, and the
  // approved design stays locked after a reload.
  const loaded = `["#preview-mockup", "#preview-artwork"].every((s) => { const i = document.querySelector(s); return i && i.complete && i.naturalWidth > 0; })`;
  await waitFor("both preview pictures", loaded, 15_000);
  // Regenerate once from the ready view: it asks first, and the new result loads in a new
  // picture element (never the old artwork under "Podgląd gotowy"). It waits out the cooldown.
  await waitFor("regenerate after the cooldown", `document.querySelector("#regenerate") && !document.querySelector("#regenerate").disabled`, 45_000);
  await evaluate(`document.querySelector("#preview-artwork").dataset.smokeOld = "1"`);
  await click("#regenerate");
  await waitFor("the regenerate confirmation", `document.querySelector("#regenerate-confirm") && document.activeElement?.id === "regenerate-back"`);
  await click("#regenerate-confirm");
  await waitFor("the regenerated preview", `document.querySelector("#progress-heading")?.textContent === ${JSON.stringify(copy.genReadyHeading)} && document.querySelector("#preview-artwork") && !document.querySelector("#preview-artwork").dataset.smokeOld`, 60_000);
  await waitFor("both regenerated pictures", loaded, 15_000);
  console.log("smoke: regenerated after the confirmation, in new picture elements");
  await click("#approve");
  await waitFor("the approve confirmation", `document.querySelector("#progress-status")?.textContent === ${JSON.stringify(copy.approveConfirm)}`);
  await screenshot("confirm");
  await click("#approve-confirm");
  const approved = `document.querySelector("#progress-heading")?.textContent === ${JSON.stringify(copy.approvedHeading)}`;
  await waitFor("the approved view", approved);
  await sleep(3000); // the per-IP rate limit, as before the first reload
  await send("Page.reload", {});
  await waitFor("the approved view after reload", `${approved} && !document.querySelector("#approve") && !document.querySelector("#regenerate")`);
  await waitFor("both pictures after reload", loaded, 15_000);
  await screenshot("approved");
  console.log("smoke: both pictures shown; approved after the confirmation, locked after a reload");

  // S5: pick a size in the design's colour, add to the cart, land on the cart page, which names
  // the design ("Projekt: Burek"). Needs the tee published and in stock (storefront/README.md).
  await waitFor("the size picker", `document.querySelector("#add-to-cart") || document.querySelector("#sizes-status")?.textContent === ${JSON.stringify(copy.sizesNotOnSale)}`, 15_000);
  if (!(await evaluate(`!!document.querySelector("#add-to-cart")`))) throw new Error("the tee is not on sale: publish mdogs-tee and set stock first");
  await evaluate(`(() => { const i = [...document.querySelectorAll("#size-picker input")].find((n) => !n.disabled); if (!i) throw new Error("no size in stock"); i.click(); })()`);
  await waitFor("add to cart enabled", `!document.querySelector("#add-to-cart").disabled`);
  await screenshot("sizes");
  await click("#add-to-cart");
  await waitFor("the cart page", `location.pathname === "/cart" && document.readyState === "complete"`, 15_000);
  await waitFor("the design label on the cart line", `document.body.textContent.includes("Projekt:") && document.body.textContent.includes("Burek")`);
  await screenshot("cart");
  console.log("smoke: added a size to the cart; the cart line names the design");
  // The cart page and the way back each send a burst (page, pictures, design, sizes): let the
  // local per-IP limit refill before and after.
  await sleep(6000);
  await send("Page.navigate", { url: `${base}/customize?preview=${encodeURIComponent(token)}` });
  await waitFor("the approved view again", `${approved} && document.querySelector("#add-to-cart")`, 15_000);
  await sleep(6000);

  await click("#start-over");
  const second = await fillAndSave(photos.small, { dropAnswer: true });
  if (second.designId === first.designId) throw new Error("start over reused the first design");
  console.log(`smoke: saved design ${second.designId} (512×512 photo, sent as is; answer lost once, the retry got the same design)`);

  // A failed generation: answer the first job poll with a failed job (the fake provider cannot
  // be told to fail). The page must word it and offer another try.
  await send("Fetch.enable", { patterns: [{ urlPattern: "*/api/customizer/generation-jobs/*", requestStage: "Request" }] });
  const poll = await held(15_000);
  const failedJob = { id: "smoke", design_id: second.designId, status: "failed", attempt: 1, error_code: "not_monochrome", terminal_reason: "validation_failed", retry_after: 0 };
  await send("Fetch.fulfillRequest", {
    requestId: poll,
    responseCode: 200,
    responseHeaders: [{ name: "Content-Type", value: "application/json" }],
    body: Buffer.from(JSON.stringify(failedJob)).toString("base64"),
  });
  await send("Fetch.disable", {});
  await waitFor("the failure view", `document.querySelector("#progress-status")?.textContent === ${JSON.stringify(copy.genFailedArtwork)} && document.querySelector("#retry-generate")`, 15_000);
  await screenshot("failed");
  console.log("smoke: a failed job shows its reason and another try");

  if (problems.length > 0) throw new Error(`page problems:\n  ${problems.join("\n  ")}`);
}

let failed = false;
try {
  await run();
  console.log("smoke: ok");
} catch (err) {
  failed = true;
  console.error(`smoke: FAIL: ${err.message}`);
  if (problems.length > 0 && !err.message.startsWith("page problems")) console.error(`  page problems:\n  ${problems.join("\n  ")}`);
} finally {
  cdp?.close();
  chrome.kill();
  await sleep(200);
  rmSync(dir, { recursive: true, force: true });
}
process.exit(failed ? 1 : 0);
