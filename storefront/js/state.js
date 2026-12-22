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

// reconcile keeps only what the fetched list still publishes.
export function reconcile(state, templates) {
  let { genre, templateId } = state;
  if (templateId !== null) {
    const t = templates.find((x) => x.id === templateId);
    if (!t) templateId = null;
    else genre = t.genre;
  }
  if (genre !== null && !templates.some((x) => x.genre === genre)) {
    return emptyState();
  }
  return { genre, templateId };
}
