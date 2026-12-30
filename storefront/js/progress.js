// Generation progress (S3): start or resume the design's job, poll it, and end in "Podgląd gotowy"
// or a failure with actions. DOM wiring only; decisions live in generation.js. Every string is
// set with textContent. One timer at a time; destroy() stops it.
import { copy } from "./copy.pl.js";
import { ApiError } from "./api.js";
import { jobPhase, failureOutcome, nextPollDelay, SLOW_AFTER_MS } from "./generation.js";
import { createPreview } from "./preview.js";
import { mountSizes } from "./sizes.js";

const phaseKeys = { queued: "genQueued", creating: "genCreating", checking: "genChecking" };
const fill = (text, vars) => text.replace(/\{(\w+)\}/g, (_, k) => String(vars[k] ?? ""));
const isGone = (err) => err instanceof ApiError && err.status === 404;
// Worth trying again by itself: no answer, a server error, a refusal for load, or a success
// whose body could not be read (a proxy or captive-portal page).
const isTransient = (err) =>
  err.kind === "network" || err.status >= 500 || (err.status === 429 && err.code === "") || (err.status >= 200 && err.status < 300);
// Failed requests in a row before the working view offers "Zacznij od nowa", and before it stops.
const WAY_OUT_AFTER = 3;
const GIVE_UP_AFTER = 8;
const setText = (node, text) => {
  if (node.textContent !== text) node.textContent = text; // no repeat for screen readers
};

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

// mountProgress renders the progress of store.get()'s design. store: {get, update(patch), clear()}.
// autoStart: generate at once (right after a save); otherwise resume from the design's status.
// onStartOver / onGone: the design is dropped (by the customer / expired on the server).
// changePhoto(design, slot) → Promise<{retryAfter} | false>: renders a picker into slot and
// replaces the design's photo; the design's cooldown once it took it, false on cancel.
// navigate(url) leaves for the cart page (S5).
export function mountProgress(root, { store, api, timers, now, random, newKey, navigate, autoStart, onStartOver, onGone, changePhoto }) {
  let alive = true;
  let timer = null;
  // Failed requests in a row; any answer resets it. offline: the last one had no answer at all.
  let failures = 0;
  let offline = false;
  const answered = () => {
    failures = 0;
    offline = false;
  };
  const later = (ms, fn) => {
    timers.clearTimeout(timer);
    timer = timers.setTimeout(() => {
      timer = null;
      if (alive) fn();
    }, ms);
  };
  const auth = () => ({ designId: store.get().designId, ownerToken: store.get().ownerToken });

  const section = el("section", "progress");
  section.id = "progress";
  section.tabIndex = -1;
  section.setAttribute("aria-labelledby", "progress-heading");
  const heading = el("h2");
  heading.id = "progress-heading";
  heading.tabIndex = -1;
  const status = el("p", "progress-status");
  status.id = "progress-status";
  status.setAttribute("role", "status");
  status.setAttribute("aria-live", "polite");
  const hint = el("p", "hint");
  hint.id = "progress-hint";
  const actions = el("div", "progress-actions");
  // pictured: the status of the design the pictures are shown for. Fresh links for a design that
  // moved on (generating in another tab) or expired hand over to that flow instead.
  // The preview calls accept only for an answer that still belongs to the pictures on screen.
  let pictured = "";
  const accept = (s, err) => {
    if (err) {
      if (!isGone(err)) return true; // the preview says it did not load
      onError(err, () => {}, 0);
      return false;
    }
    if (s.status === pictured) return true;
    resume();
    return false;
  };
  // Approve buttons are enabled only while the artwork picture is on screen; held: busy or
  // waiting out a limit, so the gate leaves them off.
  const needsArtwork = new WeakSet();
  const held = new WeakSet();
  const gate = (loaded) => {
    for (const b of actions.children) if (needsArtwork.has(b) && !held.has(b)) b.disabled = !loaded;
  };
  const preview = createPreview({ fresh: () => api.getDesign(auth()), isAlive: () => alive, onArtwork: gate, accept });
  // shop: the size picker under an approved design (S5); any other view drops it.
  const shop = el("div", "shop");
  let sizes = null;
  const dropSizes = () => {
    sizes?.destroy();
    sizes = null;
    shop.replaceChildren();
  };
  section.append(heading, status, hint, preview.node, shop, actions);
  root.replaceChildren(section);

  // view sets the texts and buttons; pictures: the design whose preview to show (else none).
  let viewSeq = 0; // counts views: a late answer checks that its view is still the one shown
  function view(headingText, statusText, hintText, buttons, { focus = false, pictures = null } = {}) {
    viewSeq++;
    dropSizes();
    pictured = pictures ? pictures.status : "";
    if (pictures) preview.show(pictures);
    else preview.clear();
    setText(heading, headingText);
    setText(status, statusText);
    setText(hint, hintText ?? "");
    // Keep the same nodes when the buttons did not change, so focus stays where it was.
    const same = buttons.length === actions.children.length && buttons.every((b, i) => actions.children[i] === b);
    if (!same) actions.replaceChildren(...buttons);
    gate(preview.artworkLoaded());
    if (focus) heading.focus();
  }
  function button(id, text, onClick, secondary = false) {
    const b = el("button", secondary ? "button button-secondary" : "button", text);
    b.type = "button";
    b.id = id;
    b.addEventListener("click", onClick);
    return b;
  }
  // One "Zacznij od nowa" node for every view: rebuilding it on each poll would drop its focus.
  const leave = button(
    "start-over",
    copy.startOver,
    () => {
      stop();
      store.clear();
      onStartOver();
    },
    true,
  );
  // working: while requests keep failing, the status says so and, after a few, offers a way out.
  const working = (statusText, hintText = "") => {
    const text = failures > 0 ? (offline ? copy.genOffline : copy.genServerTrouble) : statusText;
    view(copy.genHeading, text, hintText, failures >= WAY_OUT_AFTER ? [leave] : []);
  };
  function clearTimer() {
    timers.clearTimeout(timer);
    timer = null;
  }
  // While stuck offline, the browser's "online" event carries on once (where there is one).
  const events = typeof globalThis.addEventListener === "function" ? globalThis : null;
  let onOnline = null;
  function unlisten() {
    if (onOnline) events?.removeEventListener("online", onOnline);
    onOnline = null;
  }
  function stop() {
    alive = false;
    dropSizes();
    clearTimer();
    unlisten();
  }

  // A failed read or start: expired → onGone; transient → try again later, up to a ceiling; a
  // fault in the page → stop and log; else a dead end.
  function onError(err, again, attempt, retryAfter = 0) {
    if (isGone(err)) {
      stop();
      store.clear();
      onGone();
      return;
    }
    if (!(err instanceof ApiError)) {
      console.error("metaldogs customizer: generation view failed", err);
      offline = false; // a fault, not the connection: nothing to wait for
      showStuck(again);
      return;
    }
    if (isTransient(err)) {
      failures++;
      offline = err.kind === "network";
      // A server error may never clear up (generation not configured, a broken row): stop after
      // a while, keeping the design, so a later try or a reload carries on.
      if (failures >= GIVE_UP_AFTER) {
        showStuck(again);
        return;
      }
      working("");
      later(nextPollDelay({ attempt, retryAfter: retryAfter || err?.retryAfter || 0, random }), again);
      return;
    }
    view(copy.genFailedHeading, copy.genUnavailable, "", [leave], { focus: true });
  }

  // showStuck: given up for now; the design is kept. "Spróbuj ponownie" runs again().
  // Offline, it also carries on by itself when the connection comes back.
  function showStuck(again) {
    clearTimer();
    unlisten();
    const carryOn = () => {
      unlisten();
      failures = 0;
      working(copy.genStarting); // replaces the button: a second press cannot send another request
      again();
    };
    const retry = button("retry-generate", copy.genRetryPlain, carryOn);
    view(copy.genStuckHeading, copy.genStuck, "", [retry, leave], { focus: true });
    if (offline && events) {
      onOnline = carryOn;
      events.addEventListener("online", onOnline);
    }
  }

  // resume reads the design and continues from its status. rechecked: this read follows a 409
  // that named no job to poll; a second one then stops instead of asking again.
  // ready: what to do with a design that is still preview_ready (default: the ready view).
  async function resume(attempt = 0, rechecked = false, ready = showReady) {
    working(copy.genStarting);
    let s;
    try {
      s = await api.getDesign(auth());
    } catch (err) {
      if (alive) onError(err, () => resume(attempt + 1, rechecked, ready), attempt);
      return;
    }
    if (!alive) return;
    answered();
    const cur = store.get();
    if (s.status === "generating") {
      if (cur.jobId) poll(cur.jobId, 0);
      else generate(cur.generateKey || newKey(), 0, rechecked);
    } else if (s.status === "draft") {
      // A stored key is a start whose answer was lost: the same key finds its job.
      if (cur.generateKey) generate(cur.generateKey, 0, rechecked);
      else showDraft();
    } else if (s.status === "generation_failed") {
      if (cur.jobId) failedFromJob(cur.jobId, s);
      else showFailed({ terminalReason: "" }, s);
    } else if (s.status === "approved" || s.status === "ordered") {
      showApproved(s);
    } else {
      ready(s);
    }
  }

  // generate starts a job with key, stored first so a reload resumes this request, not a new one.
  // rechecked: as for resume. from: set when this start replaces ready artwork; a start refused
  // for the cooldown or the limit then goes back to that artwork, which is still approvable.
  async function generate(key, attempt = 0, rechecked = false, from = null) {
    store.update({ generateKey: key, jobId: "" });
    working(copy.genStarting);
    let res;
    try {
      res = await api.startGeneration({ ...auth(), key });
    } catch (err) {
      if (!alive) return;
      // A refusal is an answer: the trouble is over, whatever comes next.
      if (err instanceof ApiError && err.status >= 400 && err.status < 500 && !(err.status === 429 && err.code === "")) answered();
      if (err instanceof ApiError && err.status === 409 && err.code === "invalid_transition" && err.jobId) {
        store.update({ jobId: err.jobId }); // a job already runs for this design
        poll(err.jobId, 0);
      } else if (err instanceof ApiError && err.status === 409) {
        // conflict: the key belongs to another start (an older photo, or a start this one raced),
        // so drop it, and the job it names too: it may be the old one. Either way, or with no job
        // named, the design's status says what to do (a generating design then asks with a new
        // key, which names the running job). Starting anew here could spend an unasked attempt.
        if (rechecked) {
          showStuck(() => resume());
          return;
        }
        if (err.code === "conflict") store.update({ generateKey: "", jobId: "" });
        resume(0, true);
      } else if (from && err instanceof ApiError && (err.code === "cooldown" || err.code === "limit_reached")) {
        // Back to the artwork, read afresh: new links, the real attempts left and cooldown.
        resume();
      } else if (err instanceof ApiError && err.code === "cooldown") {
        showRetry(copy.genFailedHeading, copy.genCooldown, err.retryAfter, () => generate(key));
      } else if (err instanceof ApiError && err.code === "limit_reached") {
        view(copy.genFailedHeading, copy.genNoAttempts, "", [leave], { focus: true });
      } else if (err instanceof ApiError && err.code === "upload_unavailable") {
        view(copy.genFailedHeading, copy.genPhotoGone, "", [...photoButton(), leave], { focus: true });
      } else {
        onError(err, () => generate(key, attempt + 1, rechecked, from), attempt); // same key: never a second attempt
      }
      return;
    }
    if (!alive) return;
    answered();
    store.update({ jobId: res.jobId });
    poll(res.jobId, res.retryAfter);
  }

  function poll(jobId, firstRetryAfter) {
    const startedAt = now();
    let attempt = 0;
    working(copy.genQueued);
    const tick = async () => {
      let job;
      try {
        job = await api.getJob({ jobId, ownerToken: auth().ownerToken });
      } catch (err) {
        if (alive) onError(err, tick, attempt++);
        return;
      }
      if (!alive) return;
      answered();
      const phase = jobPhase(job);
      if (phase === "succeeded") return finish(null);
      if (phase === "failed") return finish(job);
      working(copy[phaseKeys[phase]], now() - startedAt > SLOW_AFTER_MS ? copy.genSlow : "");
      later(nextPollDelay({ attempt: attempt++, retryAfter: job.retryAfter, random }), tick);
    };
    later(nextPollDelay({ attempt: attempt++, retryAfter: firstRetryAfter, random }), tick);
  }

  // failedFromJob reads the failed job for its reason; s is the design already read.
  async function failedFromJob(jobId, s, attempt = 0) {
    let job;
    try {
      job = await api.getJob({ jobId, ownerToken: auth().ownerToken });
    } catch (err) {
      if (alive) onError(err, () => failedFromJob(jobId, s, attempt + 1), attempt);
      return;
    }
    answered();
    if (alive) showFailed(jobPhase(job) === "failed" ? job : { terminalReason: "" }, s);
  }

  // finish reads the design for its attempts and cooldown; failedJob null means success.
  async function finish(failedJob, attempt = 0) {
    let s;
    try {
      s = await api.getDesign(auth());
    } catch (err) {
      if (alive) onError(err, () => finish(failedJob, attempt + 1), attempt);
      return;
    }
    if (!alive) return;
    answered();
    // Generating again (another job, from another tab): this job's end is not the design's. Drop
    // it and its key, so the page asks with a new key and the server names the running job.
    if (s.status === "generating") {
      store.update({ jobId: "", generateKey: "" });
      return resume(0, true);
    }
    if (failedJob) showFailed(failedJob, s);
    else showReady(s);
  }

  // showReady: the pictures, "Zatwierdź projekt" and, while attempts remain, regenerate.
  function showReady(s) {
    const hintText = s.attemptsRemaining > 0 ? fill(copy.genAttemptsLeft, { n: s.attemptsRemaining }) : copy.noMoreAttempts;
    const approve = button("approve", copy.approve, () => showConfirm(s));
    needsArtwork.add(approve); // never approve artwork the customer cannot see
    view(copy.genReadyHeading, copy.genReadyLead, hintText, [approve, ...regenerate(s), leave], { focus: true, pictures: s });
  }

  // regenerate: the button while attempts remain, disabled with a countdown during the cooldown.
  // From the ready view it asks first: a new attempt replaces the current artwork for good. ask
  // false (the artwork was refused): there is nothing to keep, so it starts at once.
  function regenerate(s, ask = true) {
    if (!(s.attemptsRemaining > 0)) return [];
    const label = () => fill(copy.regenerate, { n: s.attemptsRemaining });
    const b = button("regenerate", label(), () => (ask ? showRegenerateConfirm(s) : generate(newKey())), true);
    countdown(s.retryAfter, (left) => {
      b.disabled = left > 0;
      setText(b, left > 0 ? fill(copy.regenerateIn, { s: left }) : label());
    });
    return [b];
  }

  // showConfirm: approving is final, so it is said first; one request however often pressed.
  function showConfirm(s) {
    let sending = false;
    const yes = button("approve-confirm", copy.approveYes, async () => {
      if (sending) return;
      sending = true;
      held.add(yes);
      yes.disabled = true;
      back.disabled = true;
      setText(hint, copy.approving); // the status keeps saying that this is final
      let d;
      try {
        d = await api.approveDesign(auth());
      } catch (err) {
        if (!alive) return;
        sending = false;
        held.delete(yes);
        if (seq !== viewSeq) return; // the view moved on meanwhile (a refresh followed the design)
        if (!(err instanceof ApiError)) console.error("metaldogs customizer: approve failed", err);
        if (isGone(err)) return onError(err, () => {}, 0);
        // 409: moved on (follow it), or still ready but not approvable (the artwork is gone or
        // incomplete): pressing again would only repeat the refusal.
        if (err instanceof ApiError && err.status === 409) return resume(0, false, showApproveRefused);
        if (err instanceof ApiError && (err.code === "checksum_mismatch" || err.code === "payload_too_large")) return showApproveRefused(s);
        // Lost or failed: approving an approved design answers the same, so again is safe.
        back.disabled = false;
        setText(hint, copy.approveFailed);
        if (err instanceof ApiError && err.status === 429) {
          // Pressing again at once would hit the limit again: hold it, counting the wait down.
          held.add(yes);
          yes.disabled = true;
          countdown(
            Math.max(1, err.retryAfter || 0),
            (left) => left > 0 && setText(yes, fill(copy.approveYesIn, { s: left })),
            () => {
              held.delete(yes);
              setText(yes, copy.approveYes);
              gate(preview.artworkLoaded());
            },
          );
          back.focus();
          return;
        }
        gate(preview.artworkLoaded());
        yes.focus(); // disabling it dropped focus; put it back where the customer was
        return;
      }
      if (alive) showApproved(d);
    });
    needsArtwork.add(yes);
    const back = button("approve-back", copy.approveBack, () => showReady(s), true);
    view(copy.genReadyHeading, copy.approveConfirm, "", [yes, back], { pictures: s });
    const seq = viewSeq;
    back.focus(); // the pressed button is gone; the safe choice takes focus, not "Tak"
  }

  function showApproveRefused(s) {
    const hintText = s.attemptsRemaining > 0 ? "" : copy.noMoreAttempts;
    view(copy.genFailedHeading, copy.approveRefused, hintText, [...regenerate(s, false), leave], { focus: true });
  }

  // showRegenerateConfirm: the current artwork goes for good, and an attempt is spent.
  function showRegenerateConfirm(s) {
    const yes = button("regenerate-confirm", copy.regenerateYes, () => generate(newKey(), 0, false, s));
    const no = button("regenerate-back", copy.regenerateBack, () => showReady(s), true);
    const left = Math.max(0, s.attemptsRemaining - 1);
    view(copy.genReadyHeading, fill(copy.regenerateConfirm, { n: left }), "", [yes, no], { pictures: s });
    no.focus(); // the safe choice takes focus
  }

  // showApproved: locked; only the pictures and a way to start another design.
  function showApproved(s) {
    const ordered = s.status === "ordered";
    view(copy.approvedHeading, copy.approvedLead, ordered ? copy.approvedOrdered : "", [leave], { focus: true, pictures: s });
    if (ordered) return; // re-order is a copy of the design (clone), not offered here yet
    sizes = mountSizes(shop, {
      api,
      auth,
      teeColour: s.teeColour,
      navigate,
      onGone: () => onError(new ApiError("server", "gone", undefined, { status: 404 }), () => {}, 0),
      onStale: () => resume(),
    });
  }

  function showDraft() {
    view(copy.savedHeading, copy.savedLead, "", [button("generate", copy.generate, () => generate(newKey())), leave]);
  }

  function showFailed(job, s) {
    const out = failureOutcome(job, s);
    if (!out.canRetry) {
      const text = out.noAttempts ? copy.genNoAttempts : copy[out.messageKey];
      view(copy.genFailedHeading, text, out.noAttempts ? copy[out.messageKey] : "", [leave], { focus: true });
      return;
    }
    showRetry(copy.genFailedHeading, copy[out.messageKey], s.retryAfter, () => generate(newKey()), {
      attemptsLeft: s.attemptsRemaining,
      photoFirst: out.suggestPhoto,
    });
  }

  // showRetry offers "Spróbuj ponownie", disabled with a countdown while the cooldown lasts.
  function showRetry(headingText, text, waitSeconds, onRetry, { attemptsLeft, photoFirst = false } = {}) {
    const label = () => (attemptsLeft === undefined ? copy.genRetryPlain : fill(copy.genRetry, { n: attemptsLeft }));
    const retry = button("retry-generate", label(), onRetry, photoFirst);
    const buttons = photoFirst ? [...photoButton(false), retry, leave] : [retry, ...photoButton(), leave];
    view(headingText, text, "", buttons, { focus: true });
    countdown(waitSeconds, (left) => {
      retry.disabled = left > 0;
      setText(retry, left > 0 ? fill(copy.genRetryIn, { s: left }) : label());
    });
  }

  // countdown calls show(seconds left) now and each second until 0, then done(). Counted from a
  // deadline: a throttled tab fires its timers late, the clock does not lie.
  function countdown(waitSeconds, show, done = () => {}) {
    const until = now() + Math.ceil(waitSeconds || 0) * 1000;
    const tick = () => {
      const ms = Math.max(0, until - now());
      const left = Math.ceil(ms / 1000);
      show(left);
      if (left > 0) later(ms % 1000 || 1000, tick);
      else done();
    };
    tick();
  }

  function photoButton(secondary = true) {
    if (!changePhoto) return [];
    return [
      button(
        "change-photo",
        copy.genChangePhoto,
        async () => {
          // The picker and upload own the actions area until they report back.
          clearTimer();
          status.textContent = copy.genPickPhoto;
          hint.textContent = "";
          const replaced = await changePhoto(store.get(), actions);
          if (!alive) return;
          if (!replaced) return resume();
          // The design's cooldown still runs after a photo change: wait it out, then start.
          const wait = replaced.retryAfter || 0;
          if (wait > 0) {
            countdown(
              wait,
              (left) => left > 0 && view(copy.genHeading, copy.genCooldown, fill(copy.genStartIn, { s: left }), [leave]),
              () => generate(newKey()),
            );
          } else {
            generate(newKey());
          }
        },
        secondary,
      ),
    ];
  }

  if (autoStart) generate(newKey());
  else resume();

  return { destroy: stop };
}
