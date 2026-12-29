// Page state {genre, templateId} kept in sessionStorage. Storage may be missing or throw
// (Safari private mode, storage disabled): then state is simply not kept.

export const STATE_KEY = "metaldogs.customizer.v1";

const emptyState = () => ({ genre: null, templateId: null });
const strOrNull = (v) => (typeof v === "string" && v !== "" ? v : null);

export function loadState(storage) {
  try {
    const raw = storage?.getItem(STATE_KEY);
    if (!raw) return emptyState();
    const v = JSON.parse(raw);
    if (!v || typeof v !== "object") return emptyState();
    const genre = strOrNull(v.genre);
    const templateId = strOrNull(v.templateId);
    if (v.genre != null && genre === null) return emptyState();
    if (v.templateId != null && templateId === null) return emptyState();
    return { genre, templateId };
  } catch {
    return emptyState();
  }
}

export function saveState(storage, state) {
  try {
    storage?.setItem(STATE_KEY, JSON.stringify({ genre: state.genre ?? null, templateId: state.templateId ?? null }));
  } catch {
    // State is a convenience; losing it is fine.
  }
}

// reconcile keeps only what the fetched list still publishes. A chosen design is kept even when
// another genre is open; if the open genre is gone, the chosen design's genre opens instead.
export function reconcile(state, templates) {
  const chosen = state.templateId === null ? undefined : templates.find((x) => x.id === state.templateId);
  const templateId = chosen ? chosen.id : null;
  let genre = state.genre;
  if (genre !== null && !templates.some((x) => x.genre === genre)) genre = null;
  if (genre === null && chosen) genre = chosen.genre;
  return { genre, templateId };
}

// Browsing another genre keeps the chosen design.
export function selectGenre(state, code) {
  return { genre: code, templateId: state.templateId };
}

// Choosing a design opens its genre.
export function selectTemplate(state, template) {
  return { genre: template.genre, templateId: template.id };
}

// "Zmień" clears the design and keeps the open genre.
export function clearTemplate(state) {
  return { genre: state.genre, templateId: null };
}

// The design created on this page, kept for this tab only: the owner token unlocks a private
// photo, and sessionStorage ends with the tab. S3 resumes from it.
export const DESIGN_KEY = "metaldogs.design.v1";

const nonEmpty = (v) => typeof v === "string" && v !== "";

export function loadDesign(storage) {
  try {
    const raw = storage?.getItem(DESIGN_KEY);
    if (!raw) return null;
    const v = JSON.parse(raw);
    if (!v || typeof v !== "object" || !nonEmpty(v.designId) || !nonEmpty(v.ownerToken) || !nonEmpty(v.templateId)) {
      return null;
    }
    // jobId / generateKey (S3) are optional: an S2 entry has neither.
    return { designId: v.designId, ownerToken: v.ownerToken, templateId: v.templateId, jobId: optStr(v.jobId), generateKey: optStr(v.generateKey) };
  } catch {
    return null;
  }
}

const optStr = (v) => (typeof v === "string" ? v : "");

// When the design cannot be stored, an older stored design is removed: a reload must not show
// it as this one.
export function saveDesign(storage, d) {
  try {
    storage?.setItem(
      DESIGN_KEY,
      JSON.stringify({
        designId: d.designId,
        ownerToken: d.ownerToken,
        templateId: d.templateId,
        jobId: optStr(d.jobId),
        generateKey: optStr(d.generateKey),
      }),
    );
  } catch {
    clearDesign(storage);
  }
}

export function clearDesign(storage) {
  try {
    storage?.removeItem(DESIGN_KEY);
  } catch {
    // Nothing to clear.
  }
}

// updateDesign merges fields (jobId, generateKey) into the stored design. Storing the generate key
// before the request is what lets a reload resume the same job instead of starting another.
export function updateDesign(storage, patch) {
  const cur = loadDesign(storage);
  if (cur) saveDesign(storage, { ...cur, ...patch });
}

// A save on its way: written just before the create and cleared when it succeeds or is refused,
// so a lost answer followed by a reload can be replayed (C3b: same token, same design).
export const PENDING_KEY = "metaldogs.pending.v1";

const textsOk = (t) => t && typeof t === "object" && !Array.isArray(t) && Object.values(t).every((v) => typeof v === "string");

export function loadPending(storage) {
  try {
    const raw = storage?.getItem(PENDING_KEY);
    if (!raw) return null;
    const v = JSON.parse(raw);
    if (!v || typeof v !== "object" || ![v.templateId, v.uploadId, v.ownerToken].every(nonEmpty) || !textsOk(v.texts) || typeof v.teeColour !== "string") {
      return null;
    }
    return { templateId: v.templateId, uploadId: v.uploadId, ownerToken: v.ownerToken, texts: { ...v.texts }, teeColour: v.teeColour };
  } catch {
    return null;
  }
}

export function savePending(storage, p) {
  try {
    storage?.setItem(
      PENDING_KEY,
      JSON.stringify({ templateId: p.templateId, uploadId: p.uploadId, ownerToken: p.ownerToken, texts: p.texts, teeColour: p.teeColour }),
    );
  } catch {
    // Without storage only a reload loses it; the page keeps working.
  }
}

export function clearPending(storage) {
  try {
    storage?.removeItem(PENDING_KEY);
  } catch {
    // Nothing to clear.
  }
}
