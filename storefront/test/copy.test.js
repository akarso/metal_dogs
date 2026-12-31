import { test } from "node:test";
import assert from "node:assert/strict";
import { copy, teeLabels } from "../js/copy.pl.js";

// Every key the form and errors.js can show must exist: a missing one would render as empty text.
const formKeys = [
  "teeHeading", "teeNone", "nameLabel", "titleLabel", "titleOther", "titleChoose", "titleCustomLabel",
  "photoHeading", "photoLead", "photoHintsPrefix", "photoTake", "photoPick", "photoChange", "photoPreviewAlt", "photoMissing",
  "preparing", "uploading", "saving", "save", "fixErrors", "savedHeading", "savedLead", "startOver",
  "errorNetwork", "photoTooLarge", "photoUnsupported", "photoUnreadable", "photoTooSmall", "photoBusy",
  "photoFailed", "photoExpired", "textMissing", "textTooLong", "textCharset", "textCharset_ascii",
  "textCharset_latin", "textCharset_latin_polish", "textBlocked", "textNotAnOption", "saveFailed",
  "teeUnavailable", "templateGone", "saveBusy",
  "generate", "resuming", "designGone", "genHeading", "genStarting", "genQueued", "genCreating", "genChecking",
  "genSlow", "genOffline", "genServerTrouble", "genStuckHeading", "genStuck", "genStartIn", "genReadyHeading", "genReadyLead", "previewMockup", "previewArtwork", "previewMockupAlt", "previewArtworkAlt", "previewFailed", "previewReload", "regenerate", "regenerateIn", "regenerateConfirm", "regenerateYes", "regenerateBack", "previewLoading", "approveYesIn", "noMoreAttempts", "approve", "approveConfirm", "approveYes", "approveBack", "approving", "approveFailed", "approveRefused", "approvedHeading", "approvedLead", "approvedOrdered", "sizesLegend", "sizesLoading", "sizesNotOnSale", "sizesFailed", "sizesRetry", "sizesNone", "sizeOut", "addToCart", "addingToCart", "cartConflict", "cartRefused", "cartFailed", "genAttemptsLeft", "genFailedHeading",
  "genFailedPhoto", "genFailedArtwork", "genFailed", "genPaused", "genCooldown", "genNoAttempts",
  "genUnavailable", "genPhotoGone", "genRetry", "genRetryPlain", "genRetryIn", "genChangePhoto",
  "genPickPhoto", "photoSend", "photoCancel",
];

test("every form and error key has non-empty copy", () => {
  for (const k of formKeys) assert.ok(typeof copy[k] === "string" && copy[k].trim() !== "", k);
});

test("sizeOut takes the size", () => {
  assert.ok(copy.sizeOut.includes("{size}"));
});

test("textTooLong takes the limit", () => {
  assert.ok(copy.textTooLong.includes("{max}"));
});

test("both tee colours have a label", () => {
  for (const c of ["black", "white"]) assert.ok(typeof teeLabels[c] === "string" && teeLabels[c] !== "", c);
});

test("the S1 placeholder hint is gone", () => {
  assert.equal(copy.nextSoon, undefined);
});

test("the may-already-be-saved message is gone (C3b: a retry now returns the design)", () => {
  assert.equal(copy.designMaybeSaved, undefined);
});

test("counted copy takes its number", () => {
  for (const k of ["genAttemptsLeft", "genRetry", "regenerate", "regenerateConfirm"]) assert.ok(copy[k].includes("{n}"), k);
  assert.ok(copy.genRetryIn.includes("{s}"));
  assert.ok(copy.genStartIn.includes("{s}"));
  assert.ok(copy.regenerateIn.includes("{s}"));
  assert.ok(copy.approveYesIn.includes("{s}"));
});

test("a refused add gives no instruction that may not work (retry, another size)", () => {
  assert.ok(copy.cartRefused);
  assert.ok(!/spróbuj ponownie|wybierz inny/i.test(copy.cartRefused));
});

