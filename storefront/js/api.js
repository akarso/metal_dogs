// Same-origin customizer API. All network access goes through fetchFn (injected in tests).

export class ApiError extends Error {
  constructor(kind, message) {
    super(message);
    this.name = "ApiError";
    /** @type {"network" | "server"} */
    this.kind = kind;
  }
}

const str = (v) => (typeof v === "string" ? v : "");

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

export async function listTemplates(fetchFn = globalThis.fetch) {
  let res;
  try {
    res = await fetchFn("/api/customizer/templates", {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
  } catch (err) {
    throw new ApiError("network", String(err?.message ?? err));
  }
  if (!res.ok) throw new ApiError("server", `status ${res.status}`);
  let body;
  try {
    body = await res.json();
  } catch {
    throw new ApiError("server", "invalid JSON");
  }
  if (!Array.isArray(body?.templates)) throw new ApiError("server", "missing templates");
  return body.templates.map(toTemplate);
}
