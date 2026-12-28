// Same-origin customizer API. All network access goes through fetchFn (injected in tests).

export class ApiError extends Error {
  constructor(kind, message, cause, { status = 0, code = "", field = "", reason = "", retryAfter = 0 } = {}) {
    super(message, cause === undefined ? undefined : { cause });
    this.name = "ApiError";
    /** @type {"network" | "server"} */
    this.kind = kind;
    this.status = status; // HTTP status; 0 when there was no response
    this.code = code; // the body's "error" code, "" when the body had none
    this.field = field;
    this.reason = reason;
    this.retryAfter = retryAfter; // seconds from Retry-After, 0 when absent
  }
}

const str = (v) => (typeof v === "string" ? v : "");

// A stalled API or proxy must end in the error state (with retry), never an endless "loading".
export const LIST_TIMEOUT_MS = 10_000;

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

export async function listTemplates(fetchFn = globalThis.fetch, { timeoutMs = LIST_TIMEOUT_MS } = {}) {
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
function errorFields(status, body, retryAfterHeader) {
  const retryAfter = Number.parseInt(retryAfterHeader ?? "", 10);
  return {
    status,
    code: str(body?.error),
    field: str(body?.field),
    reason: str(body?.reason),
    retryAfter: Number.isFinite(retryAfter) && retryAfter > 0 ? retryAfter : 0,
  };
}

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
        const fields = errorFields(xhr.status, body, xhr.getResponseHeader("Retry-After"));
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

export async function createDesign({ templateId, uploadId, texts, teeColour }, fetchFn = globalThis.fetch, { timeoutMs = LIST_TIMEOUT_MS } = {}) {
  const timeout = timeoutSignal(timeoutMs);
  try {
    return await postDesign(fetchFn, timeout.signal, {
      template_id: templateId,
      upload_id: uploadId,
      texts,
      tee_colour: teeColour,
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
  if (res.status !== 201) {
    const fields = errorFields(res.status, body, res.headers?.get?.("Retry-After"));
    throw new ApiError("server", `status ${res.status}`, undefined, fields);
  }
  if (typeof body?.id !== "string" || body.id === "" || typeof body?.owner_token !== "string" || body.owner_token === "") {
    throw new ApiError("server", "missing id or owner_token", undefined, { status: res.status });
  }
  return { designId: body.id, ownerToken: body.owner_token };
}
