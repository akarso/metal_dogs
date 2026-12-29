import { test } from "node:test";
import assert from "node:assert/strict";
import { fakeDocument, isDisabled } from "./fakedom.js";
import { ApiError } from "../js/api.js";
import { copy } from "../js/copy.pl.js";
import { DESIGN_KEY, loadDesign } from "../js/state.js";

const template = {
  id: "t1",
  teeColours: ["black"],
  photoRequirements: {},
  textFields: [{ key: "dog_name", role: "top_name", maxLength: 12, allowedCharset: "latin_polish", options: [], allowCustom: false }],
};

const flush = async () => {
  for (let i = 0; i < 5; i++) await new Promise((r) => setImmediate(r));
};

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

const memoryStorage = (entries = []) => {
  const m = new Map(entries);
  return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => m.set(k, String(v)), removeItem: (k) => m.delete(k), map: m };
};

const server = (status, code = "", extra = {}) => new ApiError("server", "x", undefined, { status, code, ...extra });

let instance = 0;

// mount renders a fresh form.js (its page memory included) against the fake DOM and a fake API
// whose every call waits until the test settles it.
async function mount({ storage = memoryStorage(), prepare } = {}) {
  globalThis.document = fakeDocument();
  const { mountForm } = await import(`../js/form.js?case=${++instance}`);
  const calls = { upload: [], create: [], prepare: [] };
  const api = {
    preparePhoto:
      prepare ??
      (async () => ({ blob: { type: "image/jpeg" }, dataUrl: `data:,p${calls.prepare.push(1)}`, width: 800, height: 800 })),
    uploadPhoto: (blob) => {
      const d = deferred();
      calls.upload.push({ blob, ...d });
      return d.promise;
    },
    createDesign: (body) => {
      const d = deferred();
      calls.create.push({ body, ...d });
      return d.promise;
    },
  };
  const busy = [];
  const root = document.createElement("div");
  const handle = mountForm(root, template, { storage, api, onBusy: (on) => busy.push(on) });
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
  return { root, handle, calls, busy, storage, $, status, typeName, pickPhoto, submit, settle };
}

async function filled(opts) {
  const f = await mount(opts);
  f.typeName("Rex");
  await f.pickPhoto();
  return f;
}

test("a server text error shows at its field; fixing it reuses the upload", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], server(422, "invalid_texts", { field: "dog_name", reason: "blocked_word" }));
  assert.equal(f.$("field-dog_name-error").textContent, copy.textBlocked);
  assert.equal(f.status(), copy.fixErrors);
  assert.equal(document.activeElement, f.$("field-dog_name"));

  f.typeName("Burek");
  await f.submit();
  assert.equal(f.calls.upload.length, 1, "the photo was uploaded again");
  assert.equal(f.calls.create[1].body.uploadId, "u1");
  await f.settle(f.calls.create[1], { designId: "d1", ownerToken: "tok" });
  assert.ok(f.root.querySelector("#saved"));
  assert.deepEqual(loadDesign(f.storage), { designId: "d1", ownerToken: "tok", templateId: "t1", jobId: "", generateKey: "" });
});

test("an expired upload, or one already in a design, is sent again on the next save", async () => {
  for (const [code, message] of [["upload_unavailable", copy.photoExpired]]) {
    const f = await filled();
    await f.submit();
    await f.settle(f.calls.upload[0], { uploadId: "u1" });
    await f.settle(f.calls.create[0], server(409, code));
    assert.equal(f.status(), message, code);
    await f.submit();
    assert.equal(f.calls.upload.length, 2, code);
  }
});

test("a 429 says to wait, on the upload and on the save", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], server(429));
  assert.equal(f.status(), copy.photoBusy);
  await f.submit();
  await f.settle(f.calls.upload[1], { uploadId: "u2" });
  await f.settle(f.calls.create[0], server(429));
  assert.equal(f.status(), copy.saveBusy);
});

test("the form and the design choice are locked for the whole save", async () => {
  const f = await filled();
  await f.submit();
  for (const id of ["field-dog_name", "photo-gallery", "photo-camera"]) assert.ok(isDisabled(f.$(id)), id);
  assert.equal(f.busy.at(-1), true);
  await f.submit();
  assert.equal(f.calls.upload.length, 1, "a second submit started another upload");
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  assert.ok(isDisabled(f.$("field-dog_name")), "unlocked between upload and create");
  await f.settle(f.calls.create[0], server(503, "unavailable"));
  assert.ok(!isDisabled(f.$("field-dog_name")));
  assert.equal(f.busy.at(-1), false);
});

test("a save that finishes after its form was closed does not replace the stored design", async () => {
  const other = JSON.stringify({ designId: "B", ownerToken: "tb", templateId: "t2" });
  const f = await filled({ storage: memoryStorage([[DESIGN_KEY, other]]) });
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  f.handle.destroy();
  assert.equal(f.busy.at(-1), false, "closing the form must release the design choice");
  await f.settle(f.calls.create[0], { designId: "A", ownerToken: "ta" });
  assert.equal(f.storage.map.get(DESIGN_KEY), other);
});

test("an error naming a field the form does not have still shows a message", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], server(422, "invalid_texts", { field: "subtitle", reason: "blocked_word" }));
  assert.equal(f.status(), copy.textBlocked);
  assert.ok(!isDisabled(f.$("field-dog_name")));
});

test("the form is locked while a photo is prepared", async () => {
  const prep = deferred();
  const f = await mount({ prepare: () => prep.promise });
  await f.pickPhoto();
  assert.equal(f.status(), copy.preparing);
  assert.ok(isDisabled(f.$("field-dog_name")));
  assert.equal(f.busy.at(-1), true);
  prep.resolve({ blob: { type: "image/jpeg" }, dataUrl: "data:,x", width: 800, height: 800 });
  await flush();
  assert.equal(f.status(), "");
  assert.ok(!isDisabled(f.$("field-dog_name")));
  assert.equal(f.root.querySelector(".photo-preview").src, "data:,x");
});

test("a photo that fails to prepare leaves no stuck status", async () => {
  const f = await mount({
    prepare: async () => {
      throw new Error("decode crashed");
    },
  });
  await f.pickPhoto();
  assert.equal(f.status(), "");
  assert.equal(f.$("photo-error").textContent, copy.photoUnreadable);
  assert.ok(!isDisabled(f.$("field-dog_name")));
});

test("focus stays on the status during a save and comes back after a general error", async () => {
  const f = await filled();
  f.$("save-design").focus();
  await f.submit();
  assert.equal(document.activeElement, f.root.querySelector(".form-status"));
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], server(429));
  assert.equal(document.activeElement, f.$("save-design"));
});

test("an upload refused for the photo puts focus on the photo buttons", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], server(415, "unsupported_media_type"));
  assert.equal(f.$("photo-error").textContent, copy.photoUnsupported);
  assert.equal(document.activeElement?.id, "photo-pick");
});

test("a late save that is thrown away is logged without ids", async (t) => {
  const warn = t.mock.method(console, "warn", () => {});
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  f.handle.destroy();
  await f.settle(f.calls.create[0], { designId: "design-id-7", ownerToken: "secret-token-7" });
  assert.equal(warn.mock.callCount(), 1);
  assert.doesNotMatch(String(warn.mock.calls[0].arguments.join(" ")), /design-id-7|secret-token-7/);
});

test("after a photo is prepared, focus goes back to the button that opened the picker", async () => {
  const f = await mount();
  f.$("photo-take").click();
  const input = f.$("photo-camera");
  input.files = [{ name: "dog.jpg" }];
  input.dispatch("change");
  await flush();
  assert.equal(document.activeElement?.id, "photo-take");
});

test("a retry after a lost answer sends the same upload and owner token", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], new ApiError("network", "lost"));
  await f.submit();
  const [first, retry] = f.calls.create.map((c) => c.body);
  assert.match(first.ownerToken, /^[A-Za-z0-9_-]{43}$/);
  assert.equal(retry.ownerToken, first.ownerToken);
  assert.equal(retry.uploadId, "u1");
  assert.equal(f.calls.upload.length, 1);
});

test("a dropped upload gets a new owner token with the new upload", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], server(422, "upload_unavailable"));
  assert.equal(f.status(), copy.photoExpired);
  await f.submit();
  await f.settle(f.calls.upload[1], { uploadId: "u2" });
  const [first, second] = f.calls.create.map((c) => c.body);
  assert.equal(second.uploadId, "u2");
  assert.notEqual(second.ownerToken, first.ownerToken);
});

test("a lost answer then a changed text saves in one click, with a new upload", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], new ApiError("network", "lost"));
  f.typeName("Azor");
  await f.submit();
  await f.settle(f.calls.create[1], server(422, "upload_already_attached"));
  assert.equal(f.calls.upload.length, 2, "the photo was not sent again within the same save");
  assert.notEqual(f.status(), copy.photoExpired);
  await f.settle(f.calls.upload[1], { uploadId: "u2" });
  assert.equal(f.calls.create[2].body.uploadId, "u2");
  assert.notEqual(f.calls.create[2].body.ownerToken, f.calls.create[1].body.ownerToken);
  await f.settle(f.calls.create[2], { designId: "d2", ownerToken: f.calls.create[2].body.ownerToken });
  assert.ok(f.root.querySelector("#saved"));
});

test("upload_already_attached twice in one save stops with a message", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], server(422, "upload_already_attached"));
  await f.settle(f.calls.upload[1], { uploadId: "u2" });
  await f.settle(f.calls.create[1], server(422, "upload_already_attached"));
  assert.equal(f.calls.upload.length, 2);
  assert.equal(f.status(), copy.saveFailed);
  assert.ok(!isDisabled(f.$("field-dog_name")));
});

test("a form closed before the resend sends no second photo", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  const status = f.root.querySelector(".form-status");
  f.handle.destroy();
  const before = status.textContent;
  await f.settle(f.calls.create[0], server(422, "upload_already_attached"));
  assert.equal(f.calls.upload.length, 1);
  assert.equal(f.calls.create.length, 1);
  assert.equal(status.textContent, before, "the closed form's status was written");
});

test("a resend whose upload fails shows the upload error, and the next save uploads again", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], server(422, "upload_already_attached"));
  await f.settle(f.calls.upload[1], server(413, "payload_too_large"));
  assert.equal(f.$("photo-error").textContent, copy.photoTooLarge);
  assert.ok(!isDisabled(f.$("field-dog_name")));
  await f.submit();
  assert.equal(f.calls.upload.length, 3);
});

test("upload_already_attached twice in one save is logged without ids", async (t) => {
  const warn = t.mock.method(console, "warn", () => {});
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], server(422, "upload_already_attached"));
  await f.settle(f.calls.upload[1], { uploadId: "u2" });
  await f.settle(f.calls.create[1], server(422, "upload_already_attached"));
  assert.equal(warn.mock.callCount(), 1);
  assert.doesNotMatch(warn.mock.calls[0].arguments.join(" "), /u1|u2/);
});
