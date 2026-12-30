// The design form (S2): tee colour, texts, photo, then upload and create. DOM wiring only; the
// rules live in texts.js, photo.js, errors.js and api.js. Every string is set with textContent.
import { copy, teeLabels } from "./copy.pl.js";
import { badgesFor } from "./catalog.js";
import { validateText, textLength } from "./texts.js";
import { preparePhoto } from "./photo.js";
import { uploadPhoto, createDesign, startGeneration, getJob, getDesign, patchDesignPhoto, approveDesign, listTeeSizes, addToCart, ApiError } from "./api.js";
import { uploadErrorKey, designErrorOutcome, fieldMessage } from "./errors.js";
import { loadDesign, saveDesign, clearDesign, loadPending, savePending, clearPending } from "./state.js";
import { mountProgress } from "./progress.js";
import { newOwnerToken } from "./token.js";

const OTHER = "__other__";
const RESEND = "resend"; // create() asks submit() to upload the photo again and retry once
const photoFieldKeys = new Set(["photoTooLarge", "photoUnsupported", "photoUnreadable", "photoTooSmall"]);

// The design saved on this page: kept here too, so a tab whose storage throws still shows it.
let memorySaved = null;

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

// Page memory first: it is always this page's latest design, storage may hold an older one.
function savedFor(storage, templateId) {
  const d = memorySaved ?? loadDesign(storage);
  return d && d.templateId === templateId ? d : null;
}

const defaultApi = { preparePhoto, uploadPhoto, createDesign, startGeneration, getJob, getDesign, patchDesignPhoto, approveDesign, listTeeSizes, addToCart };
const defaultTimers = { setTimeout: (fn, ms) => globalThis.setTimeout(fn, ms), clearTimeout: (t) => globalThis.clearTimeout(t) };

// mountForm renders, for the chosen template: the progress of the design this tab saved (S3), or
// a pending save replayed after a reload (C3b), or the form. onBusy(true|false) tells the page a
// save or photo is in progress, so it can lock the design choice. destroy() empties root; work
// still in flight then stores nothing. api, timers, now, random and newKey are replaced in tests.
export function mountForm(
  root,
  template,
  {
    storage,
    onBusy = () => {},
    api = defaultApi,
    timers = defaultTimers,
    now = Date.now,
    random = Math.random,
    newKey = () => crypto.randomUUID(),
    navigate = (url) => window.location.assign(url),
  },
) {
  let alive = true;
  let busy = false;
  let progress = null;
  // The saved design, page memory first (storage may throw or hold an older one).
  const store = {
    get: () => memorySaved ?? loadDesign(storage),
    update(patch) {
      memorySaved = { ...store.get(), ...patch };
      saveDesign(storage, memorySaved);
    },
    clear() {
      memorySaved = null;
      clearDesign(storage);
      clearPending(storage);
    },
  };
  const ctx = {
    storage,
    api,
    isAlive: () => alive,
    setPageBusy(on) {
      busy = on;
      onBusy(on);
    },
    saved(d) {
      memorySaved = { designId: d.designId, ownerToken: d.ownerToken, templateId: template.id, jobId: "", generateKey: "" };
      saveDesign(storage, memorySaved);
      clearPending(storage);
      showProgress(true);
    },
  };
  function showForm(message = "") {
    progress?.destroy();
    progress = null;
    renderForm(root, template, ctx, message);
  }
  function showProgress(autoStart) {
    progress?.destroy();
    progress = mountProgress(root, {
      store,
      api,
      timers,
      now,
      random,
      newKey,
      navigate,
      autoStart,
      onStartOver: () => {
        if (!alive) return;
        showForm();
        root.querySelector("input, select, button")?.focus();
      },
      onGone: () => {
        if (alive) showForm(copy.designGone);
      },
      changePhoto: (d, slot) => changePhotoInto(slot, template, d, api, () => alive, ctx.setPageBusy),
    });
  }
  // A save whose answer was lost before a reload: the same token and upload get its design back.
  async function replayPending(p) {
    const note = el("p", "form-status", copy.resuming);
    note.setAttribute("role", "status");
    root.replaceChildren(note);
    let d;
    try {
      d = await api.createDesign({ templateId: p.templateId, uploadId: p.uploadId, texts: p.texts, teeColour: p.teeColour, ownerToken: p.ownerToken });
    } catch (err) {
      if (!alive) return;
      const offline = err instanceof ApiError && err.kind === "network";
      if (!offline) clearPending(storage); // refused: this save cannot be finished
      showForm(offline ? copy.errorNetwork : "");
      return;
    }
    if (alive) ctx.saved(d);
  }
  const d = savedFor(storage, template.id);
  if (d) {
    clearPending(storage); // a stored design wins: its save is done, never replay it
    showProgress(false);
  } else {
    const p = loadPending(storage);
    if (p && p.templateId === template.id) replayPending(p);
    else showForm();
  }
  return {
    destroy() {
      alive = false;
      progress?.destroy();
      if (busy) ctx.setPageBusy(false);
      root.replaceChildren();
    },
  };
}

// A field's error and counter nodes, linked to its control for screen readers.
function describe(control, id, nodes) {
  control.id = id;
  control.setAttribute("aria-describedby", nodes.map((n) => n.id).join(" "));
}

function errorNode(id) {
  const p = el("p", "field-error");
  p.id = `${id}-error`;
  p.hidden = true;
  return p;
}

function setError(control, node, text) {
  node.textContent = text;
  node.hidden = !text;
  if (text) control.setAttribute("aria-invalid", "true");
  else control.removeAttribute("aria-invalid");
}

function teeField(template) {
  const offered = template.teeColours.filter((c) => Object.hasOwn(teeLabels, c));
  const fs = el("fieldset", "field");
  fs.append(el("legend", "", copy.teeHeading));
  if (offered.length === 0) {
    fs.append(el("p", "field-error", copy.teeNone));
    return { node: fs, value: () => "", available: false };
  }
  const radios = offered.map((c, i) => {
    const label = el("label", "choice");
    const input = document.createElement("input");
    input.type = "radio";
    input.name = "tee_colour";
    input.value = c;
    input.checked = i === 0;
    label.append(input, el("span", "", teeLabels[c]));
    fs.append(label);
    return input;
  });
  return { node: fs, value: () => radios.find((r) => r.checked)?.value ?? "", available: true };
}

// One text field: a text input, or for a bottom title with options a select plus "Inne".
function textField(spec) {
  const id = `field-${spec.key}`;
  const wrap = el("div", "field");
  const label = el("label", "", spec.role === "top_name" ? copy.nameLabel : spec.role === "bottom_title" ? copy.titleLabel : spec.key);
  const err = errorNode(id);
  const counter = el("p", "counter");
  counter.id = `${id}-count`;
  const input = document.createElement("input");
  input.type = "text";
  input.autocomplete = "off";
  input.spellcheck = false;
  input.setAttribute("autocapitalize", "words");
  let select = null;
  let touched = false;

  const usesSelect = spec.options.length > 0;
  if (usesSelect) {
    select = document.createElement("select");
    describe(select, id, [err]);
    label.htmlFor = id;
    const none = el("option", "", copy.titleChoose);
    none.value = "";
    select.append(none, ...spec.options.map((o) => Object.assign(el("option", "", o), { value: o })));
    if (spec.allowCustom) select.append(Object.assign(el("option", "", copy.titleOther), { value: OTHER }));
    const customLabel = el("label", "", copy.titleCustomLabel);
    describe(input, `${id}-custom`, [counter, err]);
    customLabel.htmlFor = input.id;
    const custom = el("div", "custom");
    custom.hidden = true;
    custom.append(customLabel, input, counter);
    wrap.append(label, select, custom, err);
    select.addEventListener("change", () => {
      custom.hidden = select.value !== OTHER;
      touched = true;
      check();
      if (select.value === OTHER) input.focus();
    });
  } else {
    describe(input, id, [counter, err]);
    label.htmlFor = id;
    wrap.append(label, input, counter, err);
  }

  const control = () => (select && select.value !== OTHER ? select : input);
  const raw = () => (select && select.value !== OTHER ? select.value : input.value);
  const updateCounter = () => {
    const n = textLength(input.value);
    counter.textContent = `${n}/${spec.maxLength}`;
    counter.classList.toggle("is-over", n > spec.maxLength);
  };
  const show = (text) => {
    setError(control(), err, text);
    if (select && control() !== select) select.removeAttribute("aria-invalid");
  };
  function check() {
    const r = validateText(spec, raw());
    show(r.ok ? "" : fieldMessage(spec, r.reason));
    return r;
  }
  input.addEventListener("input", () => {
    updateCounter();
    if (touched) check();
  });
  input.addEventListener("blur", () => {
    touched = true;
    check();
  });
  updateCounter();
  return {
    key: spec.key,
    node: wrap,
    validate: () => {
      touched = true;
      return check();
    },
    showServer: (reason) => show(fieldMessage(spec, reason)),
    focus: () => control().focus(),
  };
}

function photoField(template, onPicked) {
  const fs = el("fieldset", "field photo");
  fs.append(el("legend", "", copy.photoHeading), el("p", "hint", copy.photoLead));
  const badges = badgesFor(template.photoRequirements);
  if (badges.length > 0) {
    const list = el("ul", "badges");
    list.replaceChildren(...badges.map((b) => el("li", "badge", b)));
    fs.append(el("p", "hint", copy.photoHintsPrefix), list);
  }
  const inputs = [true, false].map((camera) => {
    const input = document.createElement("input");
    input.type = "file";
    input.accept = "image/*";
    if (camera) input.setAttribute("capture", "environment");
    input.id = camera ? "photo-camera" : "photo-gallery";
    input.hidden = true;
    input.addEventListener("change", () => {
      const file = input.files?.[0];
      input.value = "";
      if (file) onPicked(file);
    });
    return input;
  });
  const err = errorNode("photo");
  const take = el("button", "button button-secondary", copy.photoTake);
  take.id = "photo-take";
  const pick = el("button", "button button-secondary", copy.photoPick);
  pick.id = "photo-pick";
  let last = pick; // the button that opened the picker last: focus returns there
  for (const [b, input] of [
    [take, inputs[0]],
    [pick, inputs[1]],
  ]) {
    b.type = "button";
    b.setAttribute("aria-describedby", err.id);
    b.addEventListener("click", () => {
      last = b;
      input.click();
    });
  }
  const buttons = el("div", "photo-buttons");
  buttons.append(take, pick);
  const preview = el("img", "photo-preview");
  preview.alt = copy.photoPreviewAlt;
  preview.hidden = true;
  fs.append(preview, buttons, ...inputs, err);
  return {
    node: fs,
    showPreview(dataUrl) {
      preview.src = dataUrl;
      preview.hidden = false;
      pick.textContent = copy.photoChange;
    },
    clearPreview() {
      preview.removeAttribute("src");
      preview.hidden = true;
      pick.textContent = copy.photoPick;
    },
    setError: (text) => setError(pick, err, text),
    focus: () => last.focus(),
  };
}

function renderForm(root, template, { storage, api, isAlive, setPageBusy, saved }, message) {
  const form = el("form", "design-form");
  form.id = "design-form";
  form.noValidate = true;
  const status = el("p", "form-status");
  status.setAttribute("role", "status");
  status.setAttribute("aria-live", "polite");
  status.tabIndex = -1; // holds focus while the controls are disabled
  const progress = document.createElement("progress");
  progress.max = 1;
  progress.value = 0;
  progress.hidden = true;
  progress.setAttribute("aria-label", copy.uploading);
  const save = el("button", "button", copy.save);
  save.type = "submit";
  save.id = "save-design";

  const tee = teeField(template);
  const texts = template.textFields.map(textField);
  let photo = null; // {blob, dataUrl, width, height} of the chosen photo
  // {photo, uploadId, ownerToken}: kept so fixing a text does not upload again. Every save of
  // this upload sends the same token, so a retry after a lost answer gets its design back.
  let uploaded = null;
  let busy = false;
  let focusAfter = null; // where focus goes when the lock ends: the field or photo at fault

  // The form is locked while a photo is prepared too: a save pressed meanwhile would send the
  // previous photo.
  const photoUI = photoField(template, async (file) => {
    if (busy) return;
    photoUI.setError("");
    status.textContent = copy.preparing;
    status.focus();
    setBusy(true);
    let prepared;
    try {
      prepared = await api.preparePhoto(file);
    } catch {
      prepared = { error: "unreadable" };
    }
    if (!isAlive()) return;
    setBusy(false);
    photoUI.focus();
    status.textContent = "";
    if (prepared.error) {
      photo = null;
      photoUI.clearPreview();
      photoUI.setError(copy[prepared.error === "too_small" ? "photoTooSmall" : "photoUnreadable"]);
      return;
    }
    photo = prepared;
    photoUI.showPreview(prepared.dataUrl);
  });

  // Every control sits in one fieldset, disabled for the whole save: a photo or text changed
  // during a slow upload would not be the one saved.
  const body = el("fieldset", "form-body");
  const setBusy = (on) => {
    busy = on;
    setPageBusy(on);
    body.disabled = on;
    save.disabled = on || !tee.available;
    form.setAttribute("aria-busy", String(on));
  };

  async function submit() {
    status.textContent = "";
    const results = texts.map((t) => ({ field: t, result: t.validate() }));
    const firstBad = results.find((r) => !r.result.ok);
    photoUI.setError(photo ? "" : copy.photoMissing);
    if (firstBad || !photo || !tee.available) {
      status.textContent = copy.fixErrors;
      if (firstBad) firstBad.field.focus();
      else if (!photo) photoUI.focus();
      return;
    }
    const values = Object.fromEntries(results.map(({ field, result }) => [field.key, result.value]));
    // A disabled control loses focus (to <body>); the status line keeps the customer's place.
    focusAfter = null;
    status.focus();
    setBusy(true);
    try {
      await upload();
      if ((await create(values, { canResend: true })) === RESEND) {
        if (!isAlive()) return; // closed meanwhile: no second photo, no second design
        await upload();
        await create(values, { canResend: false });
      }
    } finally {
      if (isAlive()) {
        setBusy(false);
        progress.hidden = true;
        // Focusing waits for the unlock: a disabled control cannot take focus.
        if (document.activeElement === status) (focusAfter ?? save).focus();
      }
    }
  }

  async function upload() {
    if (uploaded && uploaded.photo === photo) return;
    const sending = photo;
    status.textContent = copy.uploading;
    progress.value = 0;
    progress.hidden = false;
    try {
      const res = await api.uploadPhoto(sending.blob, {
        onProgress: (f) => {
          progress.value = f;
        },
        filename: sending.blob.type === "image/png" ? "photo.png" : "photo.jpg",
      });
      uploaded = { photo: sending, uploadId: res.uploadId, ownerToken: newOwnerToken() };
    } catch (err) {
      const key = uploadErrorKey(err);
      if (photoFieldKeys.has(key)) {
        photoUI.setError(copy[key]);
        status.textContent = copy.fixErrors;
        focusAfter = photoUI;
      } else {
        status.textContent = copy[key];
      }
      throw err;
    } finally {
      progress.hidden = true;
    }
  }

  async function create(values, { canResend }) {
    status.textContent = copy.saving;
    let d;
    const request = { templateId: template.id, uploadId: uploaded.uploadId, texts: values, teeColour: tee.value(), ownerToken: uploaded.ownerToken };
    // Kept until this save succeeds or is refused, so a reload after a lost answer can replay it.
    savePending(storage, request);
    try {
      d = await api.createDesign(request);
    } catch (err) {
      if (!(err instanceof ApiError && err.kind === "network")) clearPending(storage);
      const out = designErrorOutcome(err);
      if (out.dropUpload) uploaded = null;
      if (out.resend && canResend) return RESEND;
      // Refused again with a photo sent just now: not a lost answer. Say so, without ids.
      if (out.resend) console.warn("metaldogs customizer: a new upload was refused as already attached");
      const field = out.fieldKey ? texts.find((t) => t.key === out.fieldKey) : undefined;
      if (field) {
        field.showServer(out.reason);
        status.textContent = copy.fixErrors;
        focusAfter = field;
      } else {
        status.textContent = copy[out.messageKey];
      }
      return;
    }
    // Closed meanwhile (cannot happen while the page honours onBusy): store nothing, so a newer
    // design is never replaced. The design stays on the server, unreachable: say so, without ids.
    if (!isAlive()) {
      clearPending(storage);
      console.warn("metaldogs customizer: a design saved after its form was closed was not kept");
      return;
    }
    saved(d);
    root.querySelector("#progress")?.focus();
  }

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    if (busy) return;
    // Errors are already shown by upload() and create(); nothing else to catch.
    submit().catch(() => {});
  });

  body.append(tee.node, ...texts.map((t) => t.node), photoUI.node);
  form.append(body, progress, status, save);
  setBusy(false);
  status.textContent = message;
  root.replaceChildren(form);
}

// changePhotoInto renders a photo picker into slot (S3 "Zmień zdjęcie"): prepare, upload, then
// PATCH the design's photo. Resolves {retryAfter} (the design's cooldown) once the design took
// it, false on "Anuluj". An upload that worked is reused when only the PATCH failed. setPageBusy
// locks the template choice while a photo is prepared or sent, as the S2 form does.
function changePhotoInto(slot, template, design, api, isAlive, setPageBusy) {
  return new Promise((resolve) => {
    let photo = null;
    let uploaded = null; // {photo, uploadId}
    let busy = false;
    const status = el("p", "form-status");
    status.id = "photo-status";
    status.setAttribute("role", "status");
    status.setAttribute("aria-live", "polite");
    const progress = document.createElement("progress");
    progress.max = 1;
    progress.hidden = true;
    progress.setAttribute("aria-label", copy.uploading);
    const send = el("button", "button", copy.photoSend);
    send.type = "button";
    send.id = "photo-send";
    const cancel = el("button", "button button-secondary", copy.photoCancel);
    cancel.type = "button";
    cancel.id = "photo-cancel";
    const setBusy = (on) => {
      busy = on;
      send.disabled = on;
      cancel.disabled = on;
      setPageBusy(on);
    };
    const ui = photoField(template, async (file) => {
      if (busy) return;
      ui.setError("");
      status.textContent = copy.preparing;
      setBusy(true);
      let prepared;
      try {
        prepared = await api.preparePhoto(file);
      } catch {
        prepared = { error: "unreadable" };
      }
      if (!isAlive()) return;
      setBusy(false);
      status.textContent = "";
      if (prepared.error) {
        photo = null;
        ui.clearPreview();
        ui.setError(copy[prepared.error === "too_small" ? "photoTooSmall" : "photoUnreadable"]);
        return;
      }
      photo = prepared;
      ui.showPreview(prepared.dataUrl);
    });
    send.addEventListener("click", async () => {
      if (busy) return;
      if (!photo) {
        ui.setError(copy.photoMissing);
        ui.focus();
        return;
      }
      setBusy(true);
      try {
        if (!uploaded || uploaded.photo !== photo) {
          status.textContent = copy.uploading;
          progress.hidden = false;
          const sending = photo;
          const res = await api.uploadPhoto(sending.blob, {
            onProgress: (f) => {
              progress.value = f;
            },
            filename: sending.blob.type === "image/png" ? "photo.png" : "photo.jpg",
          });
          uploaded = { photo: sending, uploadId: res.uploadId };
        }
      } catch (err) {
        if (!isAlive()) return;
        const key = uploadErrorKey(err);
        if (photoFieldKeys.has(key)) ui.setError(copy[key]);
        status.textContent = photoFieldKeys.has(key) ? copy.fixErrors : copy[key];
        progress.hidden = true;
        setBusy(false);
        return;
      }
      if (!isAlive()) return; // closed meanwhile: keep the design's photo as it was
      progress.hidden = true;
      status.textContent = copy.saving;
      let patched;
      try {
        patched = await api.patchDesignPhoto({ designId: design.designId, ownerToken: design.ownerToken, uploadId: uploaded.uploadId });
      } catch (err) {
        if (!isAlive()) return;
        const network = err instanceof ApiError && err.kind === "network";
        status.textContent = network ? copy.errorNetwork : copy.saveFailed;
        if (err instanceof ApiError && err.code === "upload_unavailable") uploaded = null;
        setBusy(false);
        return;
      }
      if (!isAlive()) return;
      setBusy(false);
      resolve({ retryAfter: patched?.retryAfter || 0 });
    });
    cancel.addEventListener("click", () => {
      if (!busy) resolve(false);
    });
    slot.replaceChildren(ui.node, progress, status, send, cancel);
    ui.focus();
  });
}
