// Size picker and add to cart (S5), shown under an approved design. The sizes come from the
// shop's variants in the design's tee colour (api.listTeeSizes); a size not in stock is shown but
// cannot be picked. Every string is set with textContent. destroy() ignores late answers.
import { copy } from "./copy.pl.js";
import { ApiError } from "./api.js";

const fill = (text, vars) => text.replace(/\{(\w+)\}/g, (_, k) => String(vars[k] ?? ""));

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

// mountSizes renders into slot. auth() → {designId, ownerToken}. navigate(url) leaves for the
// cart. onGone: the design expired (404). onStale: the design is no longer approved (409
// invalid_transition): the caller re-reads it.
export function mountSizes(slot, { api, auth, teeColour, navigate, onGone, onStale }) {
  let alive = true;
  let busy = false;
  const box = el("div", "sizes");
  box.id = "sizes";
  const status = el("p", "sizes-status");
  status.id = "sizes-status";
  status.setAttribute("role", "status");
  status.setAttribute("aria-live", "polite");
  slot.replaceChildren(box);

  const say = (text) => {
    if (status.textContent !== text) status.textContent = text;
  };

  // note stays shown once the list is back (after a refused add).
  async function load(note = "") {
    box.replaceChildren(status);
    say(note || copy.sizesLoading);
    let list;
    try {
      list = await api.listTeeSizes({ teeColour });
    } catch (err) {
      if (!alive) return;
      if (err instanceof ApiError && err.status === 404) {
        say(copy.sizesNotOnSale);
        return;
      }
      const retry = el("button", "button button-secondary", copy.sizesRetry);
      retry.type = "button";
      retry.id = "sizes-retry";
      retry.addEventListener("click", () => load(note));
      box.replaceChildren(status, retry);
      say(copy.sizesFailed);
      return;
    }
    if (!alive) return;
    if (!list.some((s) => s.inStock)) {
      say(copy.sizesNone);
      return;
    }
    render(list, note);
  }

  function render(list, note) {
    const picker = el("fieldset", "size-picker");
    picker.id = "size-picker";
    picker.append(el("legend", "", copy.sizesLegend));
    const add = el("button", "button", copy.addToCart);
    add.type = "button";
    add.id = "add-to-cart";
    add.disabled = true;
    let chosen = "";
    for (const s of list) {
      const input = el("input");
      input.type = "radio";
      input.name = "size";
      input.id = `size-${s.variantId}`;
      input.value = s.variantId;
      input.disabled = !s.inStock;
      input.addEventListener("change", () => {
        if (!input.checked) return;
        chosen = input.value;
        add.disabled = busy;
      });
      const label = el("label", s.inStock ? "size" : "size size-out", s.inStock ? s.size : fill(copy.sizeOut, { size: s.size }));
      label.setAttribute("for", input.id);
      picker.append(input, label);
    }
    add.addEventListener("click", () => submit(chosen, picker, add));
    box.replaceChildren(picker, status, add);
    say(note);
  }

  async function submit(variantId, picker, add) {
    if (busy || variantId === "") return;
    busy = true;
    picker.disabled = true;
    add.disabled = true;
    say(copy.addingToCart);
    let cartUrl;
    try {
      ({ cartUrl } = await api.addToCart({ ...auth(), variantId }));
    } catch (err) {
      if (!alive) return;
      busy = false;
      if (err instanceof ApiError && err.status === 404) {
        onGone();
        return;
      }
      if (err instanceof ApiError && err.status === 409 && err.code === "invalid_transition") {
        onStale();
        return;
      }
      // 422 (the size or the product cannot be sold now) or 409 design_mismatch (the size is not in
      // the design's colour): a retry does not help. Read the sizes again, so a size that is gone
      // disappears.
      if (err instanceof ApiError && (err.status === 422 || (err.status === 409 && err.code === "design_mismatch"))) {
        load(copy.cartRefused);
        return;
      }
      picker.disabled = false;
      add.disabled = false;
      say(err instanceof ApiError && err.status === 409 && err.code === "conflict" ? copy.cartConflict : copy.cartFailed);
      if (!(err instanceof ApiError)) console.error(err);
      return;
    }
    if (!alive) return;
    navigate(cartUrl); // busy stays on: the page is leaving
  }

  load();
  return {
    destroy() {
      alive = false;
    },
  };
}
