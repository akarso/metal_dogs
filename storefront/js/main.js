// Wires the DOM to the pure modules. Every API string is set with textContent, never as HTML.
import { copy } from "./copy.pl.js";
import { listTemplates, ApiError } from "./api.js";
import { listGenres, templatesForGenre, badgesFor } from "./catalog.js";
import { loadState, saveState, reconcile, selectGenre, selectTemplate, clearTemplate } from "./state.js";
import { mountForm } from "./form.js";

// Reading window.sessionStorage itself can throw (storage disabled); then state is not kept.
function sessionStore() {
  try {
    return window.sessionStorage;
  } catch {
    return null;
  }
}

const storage = sessionStore();
const $ = (id) => document.getElementById(id);
const ui = {
  status: $("status"),
  retry: $("retry"),
  genreSection: $("genre-section"),
  genres: $("genres"),
  gallerySection: $("gallery-section"),
  pickGenre: $("pick-genre"),
  gallery: $("gallery"),
  selection: $("selection"),
  selectionTitle: $("selection-title"),
  change: $("change"),
  designRoot: $("design-root"),
};

let templates = [];
let state = loadState(storage);
let mounted = { templateId: null, handle: null }; // the form of the chosen design
// True while the form saves or prepares a photo: the design cannot change under it.
let formBusy = false;

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function setState(next) {
  state = next;
  saveState(storage, state);
  render();
}

function showStatus(text, { retry = false } = {}) {
  ui.status.textContent = text;
  ui.retry.hidden = !retry;
}

function focusWhere(container, key, value) {
  for (const node of container.querySelectorAll("button")) {
    if (node.dataset[key] === value) {
      node.focus();
      return;
    }
  }
}

function renderGenres() {
  ui.genres.replaceChildren(
    ...listGenres(templates).map(({ code, label }) => {
      const b = el("button", "button genre", label);
      b.type = "button";
      b.dataset.genre = code;
      b.setAttribute("aria-pressed", String(code === state.genre));
      b.addEventListener("click", () => {
        setState(selectGenre(state, code));
        focusWhere(ui.genres, "genre", code);
      });
      return b;
    }),
  );
}

function renderCard(t) {
  const selected = t.id === state.templateId;
  const li = el("li", selected ? "card is-selected" : "card");
  const ph = el("div", "placeholder");
  ph.setAttribute("role", "img");
  ph.setAttribute("aria-label", copy.placeholder);
  const badges = el("ul", "badges");
  badges.replaceChildren(...badgesFor(t.photoRequirements).map((b) => el("li", "badge", b)));
  const choose = el("button", "button", selected ? copy.chosen : copy.choose);
  choose.type = "button";
  choose.dataset.template = t.id;
  choose.setAttribute("aria-pressed", String(selected));
  choose.disabled = formBusy;
  choose.addEventListener("click", () => {
    setState(selectTemplate(state, t));
    focusWhere(ui.gallery, "template", t.id);
  });
  li.append(ph, el("h3", "card-title", t.title), badges, choose);
  return li;
}

function renderGallery() {
  ui.pickGenre.hidden = state.genre !== null;
  ui.gallery.replaceChildren(...(state.genre === null ? [] : templatesForGenre(templates, state.genre).map(renderCard)));
}

function renderSelection() {
  const t = templates.find((x) => x.id === state.templateId);
  ui.selection.hidden = !t;
  ui.selectionTitle.textContent = t ? `${copy.selectedPrefix} ${t.title}` : "";
  // Re-rendering keeps the form (and what the customer typed) while the design stays chosen.
  const id = t ? t.id : null;
  if (mounted.templateId === id) return;
  mounted.handle?.destroy();
  mounted = { templateId: id, handle: t ? mountForm(ui.designRoot, t, { storage, onBusy: setFormBusy }) : null };
}

function setFormBusy(on) {
  formBusy = on;
  ui.change.disabled = on;
  for (const b of ui.gallery.querySelectorAll("button")) b.disabled = on;
}

function render() {
  ui.genreSection.hidden = templates.length === 0;
  ui.gallerySection.hidden = templates.length === 0;
  renderGenres();
  renderGallery();
  renderSelection();
}

async function load() {
  showStatus(copy.loading);
  ui.genreSection.hidden = true;
  ui.gallerySection.hidden = true;
  ui.selection.hidden = true;
  try {
    templates = await listTemplates();
  } catch (err) {
    templates = [];
    const network = err instanceof ApiError && err.kind === "network";
    showStatus(network ? copy.errorNetwork : copy.errorServer, { retry: true });
    return;
  }
  if (templates.length === 0) {
    showStatus(copy.empty);
    return;
  }
  showStatus("");
  setState(reconcile(state, templates));
}

function init() {
  document.title = copy.pageTitle;
  for (const node of document.querySelectorAll("[data-copy]")) {
    const text = copy[node.dataset.copy];
    if (typeof text === "string") node.textContent = text;
  }
  ui.retry.addEventListener("click", () => load());
  ui.change.addEventListener("click", () => {
    setState(clearTemplate(state));
    const first = ui.gallery.querySelector("button");
    if (first) first.focus();
  });
  load();
}

init();
