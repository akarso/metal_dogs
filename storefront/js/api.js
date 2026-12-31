// Same-origin customizer API. All network access goes through fetchFn (injected in tests).

export class ApiError extends Error {
  constructor(kind, message, cause, { status = 0, code = "", field = "", reason = "", retryAfter = 0, jobId = "" } = {}) {
    super(message, cause === undefined ? undefined : { cause });
    this.name = "ApiError";
    /** @type {"network" | "server"} */
    this.kind = kind;
    this.status = status; // HTTP status; 0 when there was no response
    this.code = code; // the body's "error" code, "" when the body had none
    this.field = field;
    this.reason = reason;
    this.retryAfter = retryAfter; // seconds: JSON retry_after, else the Retry-After header; 0 when absent
    this.jobId = jobId; // generate: the active or prior job, when the server names it
  }
}

const str = (v) => (typeof v === "string" ? v : "");

// A stalled API or proxy must end in the error state (with retry), never an endless "loading".
export const REQUEST_TIMEOUT_MS = 10_000;

// AbortSignal.timeout needs Safari 16 / Chrome 103; the page supports Safari 15.4 / Chrome 93,
// so fall back to an AbortController with the same TimeoutError reason.
function timeoutSignal(ms) {
  if (typeof AbortSignal.timeout === "function") return { signal: AbortSignal.timeout(ms), clear: () => {} };
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(new DOMException("signal timed out", "TimeoutError")), ms);
  return { signal: controller.signal, clear: () => clearTimeout(timer) };
}

const isAbort = (err) => err?.name === "TimeoutError" || err?.name === "AbortError";

// Rows the page cannot key or group are dropped: an empty id would select several cards,
// an empty genre would render an unlabeled genre button.
const usable = (dto) => typeof dto?.id === "string" && dto.id !== "" && typeof dto.genre === "string" && dto.genre !== "";

const strings = (v) => (Array.isArray(v) ? v.filter((x) => typeof x === "string") : []);

// Editable text rows the form cannot key are dropped; the server would refuse them anyway.
function toTextFields(tf) {
  const rows = Array.isArray(tf?.editable) ? tf.editable : [];
  return rows
    .filter((e) => typeof e?.key === "string" && e.key !== "")
    .map((e) => ({
      key: e.key,
      role: str(e.role),
      maxLength: Number.isInteger(e.max_length) ? e.max_length : 0,
      allowedCharset: str(e.allowed_charset),
      options: strings(e.options),
      allowCustom: e.allow_custom === true,
    }));
}

function toTemplate(dto) {
  const pr = dto?.photo_requirements ?? {};
  return {
    id: str(dto?.id),
    slug: str(dto?.slug),
    title: str(dto?.title) || str(dto?.slug),
    genre: str(dto?.genre),
    photoRequirements: {
      pose: str(pr.pose),
      backgroundHint: str(pr.background_hint),
      lightingHint: str(pr.lighting_hint),
    },
    textFields: toTextFields(dto?.text_fields),
    teeColours: strings(dto?.tee_colours),
  };
}

export async function listTemplates(fetchFn = globalThis.fetch, { timeoutMs = REQUEST_TIMEOUT_MS } = {}) {
  const timeout = timeoutSignal(timeoutMs);
  try {
    return await fetchTemplates(fetchFn, timeout.signal);
  } finally {
    timeout.clear();
  }
}

async function fetchTemplates(fetchFn, signal) {
  let res;
  try {
    res = await fetchFn("/api/customizer/templates", {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
      signal,
    });
  } catch (err) {
    throw new ApiError("network", String(err?.message ?? err), err);
  }
  if (!res.ok) throw new ApiError("server", `status ${res.status}`);
  let body;
  try {
    body = await res.json();
  } catch (err) {
    // The timeout also covers the body: a stalled download is a connection problem, not bad data.
    if (isAbort(err)) throw new ApiError("network", "body timed out", err);
    throw new ApiError("server", "invalid JSON", err);
  }
  if (!Array.isArray(body?.templates)) throw new ApiError("server", "missing templates");
  const rows = body.templates.filter(usable);
  const dropped = body.templates.length - rows.length;
  // Count only: row contents stay out of the console.
  if (dropped > 0) console.warn(`metaldogs customizer: dropped ${dropped} template row(s) without id or genre`);
  return rows.map(toTemplate);
}

// The error fields of a JSON error body; a body that is not JSON (a proxy page) gives none.
function errorFields(status, body, headers) {
  return {
    status,
    code: str(body?.error),
    field: str(body?.field),
    reason: str(body?.reason),
    retryAfter: seconds(body?.retry_after) || seconds(Number.parseInt(headers?.get?.("Retry-After") ?? "", 10)),
    jobId: str(body?.job_id),
  };
}

const seconds = (v) => (Number.isFinite(v) && v > 0 ? v : 0);

function parseJSON(text) {
  try {
    return JSON.parse(text);
  } catch {
    return undefined;
  }
}

// Phone uploads on a slow connection take long; a stalled one still ends as a network error.
export const UPLOAD_TIMEOUT_MS = 120_000;

// uploadPhoto uses XMLHttpRequest: upload.onprogress is the only upload progress API the
// supported browsers have. onProgress gets the sent fraction (0..1).
export function uploadPhoto(
  blob,
  { xhrFactory = () => new XMLHttpRequest(), onProgress = () => {}, timeoutMs = UPLOAD_TIMEOUT_MS, filename = "photo" } = {},
) {
  return new Promise((resolve, reject) => {
    const xhr = xhrFactory();
    xhr.open("POST", "/api/customizer/uploads");
    xhr.timeout = timeoutMs;
    xhr.setRequestHeader("Accept", "application/json");
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && e.total > 0) onProgress(e.loaded / e.total);
    };
    const failed = (what) => () => reject(new ApiError("network", `upload ${what}`));
    xhr.onerror = failed("failed");
    xhr.ontimeout = failed("timed out");
    xhr.onabort = failed("aborted");
    xhr.onload = () => {
      const body = parseJSON(xhr.responseText);
      if (xhr.status !== 201) {
        const fields = errorFields(xhr.status, body, { get: (h) => xhr.getResponseHeader(h) });
        reject(new ApiError("server", `status ${xhr.status}`, undefined, fields));
        return;
      }
      if (typeof body?.upload_id !== "string" || body.upload_id === "") {
        reject(new ApiError("server", "missing upload_id", undefined, { status: xhr.status }));
        return;
      }
      resolve({ uploadId: body.upload_id, width: Number(body.width) || 0, height: Number(body.height) || 0 });
    };
    const form = new FormData();
    form.append("file", blob, filename);
    xhr.send(form);
  });
}

export async function createDesign({ templateId, uploadId, texts, teeColour, ownerToken }, fetchFn = globalThis.fetch, { timeoutMs = REQUEST_TIMEOUT_MS } = {}) {
  const timeout = timeoutSignal(timeoutMs);
  try {
    return await postDesign(fetchFn, timeout.signal, {
      template_id: templateId,
      upload_id: uploadId,
      texts,
      tee_colour: teeColour,
      owner_token: ownerToken,
    });
  } finally {
    timeout.clear();
  }
}

async function postDesign(fetchFn, signal, payload) {
  let res;
  try {
    res = await fetchFn("/api/customizer/designs", {
      method: "POST",
      credentials: "same-origin",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify(payload),
      signal,
    });
  } catch (err) {
    throw new ApiError("network", String(err?.message ?? err), err);
  }
  let body;
  try {
    body = await res.json();
  } catch (err) {
    if (isAbort(err)) throw new ApiError("network", "body timed out", err);
    body = undefined;
  }
  // 201 created; 200 a retry the server matched to the design it already made (C3b).
  if (res.status !== 201 && res.status !== 200) {
    const fields = errorFields(res.status, body, res.headers);
    throw new ApiError("server", `status ${res.status}`, undefined, fields);
  }
  if (typeof body?.id !== "string" || body.id === "" || typeof body?.owner_token !== "string" || body.owner_token === "") {
    throw new ApiError("server", "missing id or owner_token", undefined, { status: res.status });
  }
  return { designId: body.id, ownerToken: body.owner_token };
}

// Design-scoped calls (S3). The owner token goes in Authorization only, never in the URL.
async function authed(fetchFn, method, path, ownerToken, { headers = {}, body, ok = [200] } = {}) {
  const timeout = timeoutSignal(REQUEST_TIMEOUT_MS);
  let res;
  try {
    res = await fetchFn(path, {
      method,
      credentials: "same-origin",
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${ownerToken}`,
        ...(body === undefined ? {} : { "Content-Type": "application/json" }),
        ...headers,
      },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: timeout.signal,
    });
  } catch (err) {
    timeout.clear();
    throw new ApiError("network", String(err?.message ?? err), err);
  }
  let data;
  try {
    data = await res.json();
  } catch (err) {
    if (isAbort(err)) throw new ApiError("network", "body timed out", err);
    data = undefined;
  } finally {
    timeout.clear();
  }
  if (!ok.includes(res.status)) throw new ApiError("server", `status ${res.status}`, undefined, errorFields(res.status, data, res.headers));
  return data;
}

const designPath = (id) => `/api/customizer/designs/${encodeURIComponent(id)}`;
const missing = (status) => new ApiError("server", "unexpected body", undefined, { status });

// previewUrl keeps a signed preview link only if it is a same-origin path (local media) or an
// https URL (the bucket, allowed by the page CSP); anything else is not used as an image src.
function previewUrl(v) {
  if (typeof v !== "string") return "";
  const s = v.trim();
  if (s.startsWith("/")) return s[1] === "/" || s[1] === "\\" ? "" : s;
  try {
    return new URL(s).protocol === "https:" ? s : "";
  } catch {
    return "";
  }
}

function toDesignState(data) {
  if (typeof data?.status !== "string" || data.status === "") throw missing(200);
  return {
    status: data.status,
    attemptsRemaining: Number.isFinite(data.generation_attempts_remaining) ? data.generation_attempts_remaining : 0,
    retryAfter: seconds(data.retry_after),
    artworkUrl: previewUrl(data.artwork_preview_url),
    mockupUrl: previewUrl(data.mockup_preview_url),
    teeColour: str(data.tee_colour),
  };
}

// startGeneration asks for a generation job. key is the Idempotency-Key: the same key returns the
// same job, so a retry or a resume never spends a second attempt.
export async function startGeneration({ designId, ownerToken, key }, fetchFn = globalThis.fetch) {
  const data = await authed(fetchFn, "POST", `${designPath(designId)}/generate`, ownerToken, {
    headers: { "Idempotency-Key": key },
    ok: [202],
  });
  if (typeof data?.job_id !== "string" || data.job_id === "") throw missing(202);
  return { jobId: data.job_id, status: str(data.status), retryAfter: seconds(data.retry_after) };
}

export async function getJob({ jobId, ownerToken }, fetchFn = globalThis.fetch) {
  const data = await authed(fetchFn, "GET", `/api/customizer/generation-jobs/${encodeURIComponent(jobId)}`, ownerToken);
  if (typeof data?.status !== "string" || data.status === "") throw missing(200);
  return { status: data.status, terminalReason: str(data.terminal_reason), errorCode: str(data.error_code), retryAfter: seconds(data.retry_after) };
}

export async function getDesign({ designId, ownerToken }, fetchFn = globalThis.fetch) {
  return toDesignState(await authed(fetchFn, "GET", designPath(designId), ownerToken));
}

// patchDesignPhoto replaces the design's photo; the design returns to draft.
export async function patchDesignPhoto({ designId, ownerToken, uploadId }, fetchFn = globalThis.fetch) {
  return toDesignState(await authed(fetchFn, "PATCH", designPath(designId), ownerToken, { body: { upload_id: uploadId } }));
}

// approveDesign freezes the design's artwork as final (C6). Approving an approved design again
// answers the same, so a retry after a lost answer is safe.
export async function approveDesign({ designId, ownerToken }, fetchFn = globalThis.fetch) {
  const data = await authed(fetchFn, "POST", `${designPath(designId)}/approve`, ownerToken);
  return toDesignState(data?.design);
}

// The tee's variants (S5). A variant's tee colour is read from its SKU, the same rule the cart
// uses (ADR-0010): the tee_colour attribute is display only. A SKU outside the scheme (an E1
// size-only SKU, one renamed in the admin) is never offered.
const TEE_SKU = /^MDOGS-TEE-(BLK|WHT)-([A-Z0-9]+)$/;
const TEE_CODE = { black: "BLK", white: "WHT" };
const SIZE_ORDER = ["S", "M", "L", "XL", "XXL"];
const sizeRank = (size) => {
  const i = SIZE_ORDER.indexOf(size);
  return i === -1 ? SIZE_ORDER.length : i;
};

// listTeeSizes lists the sizes of the tee in the design's colour ("" = black, before C8), in size
// order. inStock: the offer says it can be sold now or on backorder. 404: the tee is not on sale.
export async function listTeeSizes({ teeColour }, fetchFn = globalThis.fetch) {
  const code = TEE_CODE[teeColour || "black"];
  const timeout = timeoutSignal(REQUEST_TIMEOUT_MS);
  let res;
  let body;
  try {
    res = await fetchFn("/api/v1/products/mdogs-tee/variants?limit=100", {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
      signal: timeout.signal,
    });
    body = await res.json().catch((err) => {
      if (isAbort(err)) throw err;
      return undefined;
    });
  } catch (err) {
    throw new ApiError("network", String(err?.message ?? err), err);
  } finally {
    timeout.clear();
  }
  if (!res.ok) throw new ApiError("server", `status ${res.status}`, undefined, { status: res.status });
  const variants = body?.data?.variants;
  if (!Array.isArray(variants)) throw missing(res.status);
  const offers = body.data.offers ?? {};
  return variants
    .map((v) => ({ id: str(v?.ID), match: TEE_SKU.exec(str(v?.SKU)) }))
    .filter(({ id, match }) => id !== "" && match !== null && match[1] === code)
    .map(({ id, match }) => ({ variantId: id, size: match[2], inStock: offers[id]?.in_stock === true || offers[id]?.backorder === true }))
    .sort((a, b) => sizeRank(a.size) - sizeRank(b.size) || a.size.localeCompare(b.size));
}

// cartPath keeps a same-origin path; anything else goes to the cart page.
function cartPath(v) {
  const s = str(v);
  return s.startsWith("/") && s[1] !== "/" && s[1] !== "\\" ? s : "/cart";
}

// addToCart puts the approved design on the session cart as one line of variantId (E2). The
// answer sets the cart cookie; cartUrl is where to go next.
export async function addToCart({ designId, ownerToken, variantId }, fetchFn = globalThis.fetch) {
  const data = await authed(fetchFn, "POST", `${designPath(designId)}/add-to-cart`, ownerToken, { body: { variant_id: variantId } });
  return { cartUrl: cartPath(data?.cart_url) };
}
