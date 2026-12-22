// Same-origin customizer API. All network access goes through fetchFn (injected in tests).

export class ApiError extends Error {
  constructor(kind, message, cause) {
    super(message, cause === undefined ? undefined : { cause });
    this.name = "ApiError";
    /** @type {"network" | "server"} */
    this.kind = kind;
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
