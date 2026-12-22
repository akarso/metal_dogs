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
  let res;
  try {
    res = await fetchFn("/api/customizer/templates", {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
      signal: AbortSignal.timeout(timeoutMs),
    });
  } catch (err) {
    throw new ApiError("network", String(err?.message ?? err), err);
  }
  if (!res.ok) throw new ApiError("server", `status ${res.status}`);
  let body;
  try {
    body = await res.json();
  } catch {
    throw new ApiError("server", "invalid JSON");
  }
  if (!Array.isArray(body?.templates)) throw new ApiError("server", "missing templates");
  return body.templates.filter(usable).map(toTemplate);
}
