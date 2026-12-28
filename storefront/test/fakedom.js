// A small fake DOM for test/form.test.js only: just what form.js touches. Not a browser: no
// layout, no default actions, querySelector takes "#id", "tag" and ".class" lists only (no
// attribute selectors, no :disabled). Disabled fieldsets and focus follow the browser: a
// disabled control cannot take focus. Extend it here when form.js needs more.

class FakeEvent {
  constructor(type) {
    this.type = type;
    this.defaultPrevented = false;
  }
  preventDefault() {
    this.defaultPrevented = true;
  }
}

export class FakeElement {
  constructor(doc, tag) {
    this.ownerDocument = doc;
    this.tagName = tag.toUpperCase();
    this.children = [];
    this.parent = null;
    this.attributes = new Map();
    this.listeners = new Map();
    this.className = "";
    this.id = "";
    this.hidden = false;
    this.disabled = false;
    this.value = "";
    this._text = "";
    this.dataset = {};
    const el = this;
    this.classList = {
      toggle(name, on) {
        const set = new Set(el.className.split(" ").filter(Boolean));
        if (on ?? !set.has(name)) set.add(name);
        else set.delete(name);
        el.className = [...set].join(" ");
      },
      contains: (name) => el.className.split(" ").includes(name),
    };
  }
  get textContent() {
    return this._text + this.children.map((c) => c.textContent).join("");
  }
  set textContent(v) {
    this.children = [];
    this._text = String(v);
  }
  setAttribute(k, v) {
    this.attributes.set(k, String(v));
  }
  getAttribute(k) {
    return this.attributes.has(k) ? this.attributes.get(k) : null;
  }
  removeAttribute(k) {
    this.attributes.delete(k);
  }
  hasAttribute(k) {
    return this.attributes.has(k);
  }
  append(...nodes) {
    for (const n of nodes) {
      n.parent = this;
      this.children.push(n);
    }
  }
  replaceChildren(...nodes) {
    this.children = [];
    this._text = "";
    this.append(...nodes);
  }
  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, []);
    this.listeners.get(type).push(fn);
  }
  dispatch(type) {
    const e = new FakeEvent(type);
    for (const fn of this.listeners.get(type) ?? []) fn(e);
    return e;
  }
  click() {
    if (!isDisabled(this)) this.dispatch("click");
  }
  focus() {
    if (!isDisabled(this)) this.ownerDocument.activeElement = this;
  }
  *walk() {
    for (const c of this.children) {
      yield c;
      yield* c.walk();
    }
  }
  querySelectorAll(selector) {
    const parts = selector.split(",").map((s) => s.trim());
    const hit = (n) =>
      parts.some((p) =>
        p.startsWith("#") ? n.id === p.slice(1) : p.startsWith(".") ? n.classList.contains(p.slice(1)) : n.tagName === p.toUpperCase(),
      );
    return [...this.walk()].filter(hit);
  }
  querySelector(selector) {
    return this.querySelectorAll(selector)[0] ?? null;
  }
}

// isDisabled is :disabled: the control's own flag or any disabled fieldset around it.
export function isDisabled(node) {
  for (let n = node; n; n = n.parent) if (n.disabled && (n === node || n.tagName === "FIELDSET")) return true;
  return false;
}

export function fakeDocument() {
  const doc = {
    activeElement: null,
    createElement: (tag) => new FakeElement(doc, tag),
  };
  return doc;
}
