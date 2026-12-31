// Shared by form.test.js and progress.test.js: mountForm on the fake DOM with a fake API whose
// every call waits until the test settles it, fake timers and counted keys.
import { fakeDocument } from "./fakedom.js";
import { ApiError } from "../js/api.js";

export const template = {
  id: "t1",
  teeColours: ["black"],
  photoRequirements: {},
  textFields: [{ key: "dog_name", role: "top_name", maxLength: 12, allowedCharset: "latin_polish", options: [], allowCustom: false }],
};

export const flush = async () => {
  for (let i = 0; i < 5; i++) await new Promise((r) => setImmediate(r));
};

export function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

export const memoryStorage = (entries = []) => {
  const m = new Map(entries);
  return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => m.set(k, String(v)), removeItem: (k) => m.delete(k), map: m };
};

export const server = (status, code = "", extra = {}) => new ApiError("server", "x", undefined, { status, code, ...extra });

// fakeTimers: the test runs due callbacks with advance(ms); pending() counts what is scheduled.
export function fakeTimers() {
  let clock = 0;
  let seq = 0;
  const queue = new Map();
  return {
    setTimeout(fn, ms) {
      const id = ++seq;
      queue.set(id, { at: clock + ms, fn });
      return id;
    },
    clearTimeout(id) {
      queue.delete(id);
    },
    now: () => clock,
    pending: () => queue.size,
    // jump moves the clock without firing anything, like a tab the browser throttled.
    jump(ms) {
      clock += ms;
    },
    async advance(ms) {
      const until = clock + ms;
      for (;;) {
        const due = [...queue.entries()].filter(([, t]) => t.at <= until).sort((a, b) => a[1].at - b[1].at)[0];
        if (!due) break;
        queue.delete(due[0]);
        clock = Math.max(clock, due[1].at);
        due[1].fn();
        await flush();
      }
      clock = until;
    },
  };
}

const recorded = ["uploadPhoto", "createDesign", "startGeneration", "getJob", "getDesign", "patchDesignPhoto", "approveDesign", "listTeeSizes", "addToCart"];
const callName = { uploadPhoto: "upload", createDesign: "create", startGeneration: "generate", getJob: "job", getDesign: "design", patchDesignPhoto: "patch", approveDesign: "approve", listTeeSizes: "sizes", addToCart: "add" };

let instance = 0;

// mount renders a fresh form.js (its page memory included) against the fake DOM.
export async function mount({ storage = memoryStorage(), prepare, tmpl = template } = {}) {
  globalThis.document = fakeDocument();
  const { mountForm } = await import(`../js/form.js?case=${++instance}`);
  const calls = { prepare: [] };
  const api = {
    preparePhoto:
      prepare ??
      (async () => ({ blob: { type: "image/jpeg" }, dataUrl: `data:,p${calls.prepare.push(1)}`, width: 800, height: 800 })),
  };
  for (const fn of recorded) {
    const name = callName[fn];
    calls[name] = [];
    api[fn] = (body) => {
      const d = deferred();
      calls[name].push({ body, ...d });
      return d.promise;
    };
  }
  const timers = fakeTimers();
  let keys = 0;
  const busy = [];
  const root = document.createElement("div");
  const went = [];
  const handle = mountForm(root, tmpl, {
    storage,
    api,
    navigate: (url) => went.push(url),
    onBusy: (on) => busy.push(on),
    timers,
    now: timers.now,
    random: () => 0.5,
    newKey: () => `key-${++keys}`,
  });
  await flush();
  const $ = (id) => root.querySelector(`#${id}`);
  const status = () => root.querySelector(".form-status")?.textContent;
  const typeName = (v) => {
    $("field-dog_name").value = v;
    $("field-dog_name").dispatch("input");
  };
  const pickPhoto = async () => {
    const input = $("photo-gallery");
    input.files = [{ name: "dog.jpg" }];
    input.dispatch("change");
    await flush();
  };
  const submit = async () => {
    $("design-form").dispatch("submit");
    await flush();
  };
  const settle = async (call, value) => {
    if (value instanceof Error) call.reject(value);
    else call.resolve(value);
    await flush();
  };
  const click = async (id) => {
    $(id).click();
    await flush();
  };
  return { root, handle, calls, busy, storage, timers, went, $, status, typeName, pickPhoto, submit, settle, click };
}

export async function filled(opts) {
  const f = await mount(opts);
  f.typeName("Rex");
  await f.pickPhoto();
  return f;
}
