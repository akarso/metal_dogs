// Pure catalog helpers: genres, filtering and badges. No DOM, no network.
import { genreLabels, poseLabels, backgroundLabels, lightingLabels } from "./copy.pl.js";

const own = (table, key) => (typeof key === "string" && Object.hasOwn(table, key) ? table[key] : undefined);

export function genreLabel(code) {
  const known = own(genreLabels, code);
  if (known) return known;
  const text = String(code ?? "").replaceAll("_", " ");
  return text.charAt(0).toUpperCase() + text.slice(1);
}

export function listGenres(templates) {
  const codes = [...new Set(templates.map((t) => t.genre))];
  return codes
    .map((code) => ({ code, label: genreLabel(code) }))
    .sort((a, b) => a.label.localeCompare(b.label, "pl"));
}

export function templatesForGenre(templates, code) {
  return templates.filter((t) => t.genre === code);
}

export function badgesFor(photoRequirements) {
  const pr = photoRequirements ?? {};
  return [own(poseLabels, pr.pose), own(backgroundLabels, pr.backgroundHint), own(lightingLabels, pr.lightingHint)].filter(
    Boolean,
  );
}
