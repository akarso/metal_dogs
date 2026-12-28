// Server and network errors as copy keys (copy.pl.js). The page never shows the server's own
// message: codes are stable, wording is ours.
import { ApiError } from "./api.js";
import { copy } from "./copy.pl.js";

const isNetwork = (err) => err instanceof ApiError && err.kind === "network";
const codeOf = (err) => (err instanceof ApiError ? err.code : "");

const uploadKeys = {
  payload_too_large: "photoTooLarge",
  unsupported_media_type: "photoUnsupported",
  invalid_image: "photoUnreadable",
  dimensions_out_of_range: "photoTooSmall",
  too_many_requests: "photoBusy",
};

export function uploadErrorKey(err) {
  if (isNetwork(err)) return "errorNetwork";
  // By status too: the platform rate limiter's 429 body has no plain "error" code.
  if (err instanceof ApiError && err.status === 429) return "photoBusy";
  return uploadKeys[codeOf(err)] ?? "photoFailed";
}

const textKeys = {
  missing: "textMissing",
  too_long: "textTooLong",
  charset: "textCharset",
  blocked_word: "textBlocked",
  not_an_option: "textNotAnOption",
};

const designKeys = {
  invalid_tee_colour: "teeUnavailable",
  template_unavailable: "templateGone",
  upload_unavailable: "photoExpired",
  // The photo is already in a design: almost always this one, saved before the answer was lost.
  upload_already_attached: "designMaybeSaved",
};
const dropsUpload = new Set(["photoExpired", "designMaybeSaved"]);

// designErrorOutcome says where a failed create shows: at a field (fieldKey + reason) or as a
// general message. dropUpload: the uploaded photo can no longer be used; the next save uploads again.
export function designErrorOutcome(err) {
  if (isNetwork(err)) return { messageKey: "errorNetwork", dropUpload: false };
  if (err instanceof ApiError && err.status === 429) return { messageKey: "saveBusy", dropUpload: false };
  const code = codeOf(err);
  if (code === "invalid_texts") {
    const key = textKeys[err.reason];
    if (key && err.field) return { fieldKey: err.field, reason: err.reason, messageKey: key, dropUpload: false };
    return { messageKey: "saveFailed", dropUpload: false };
  }
  const key = designKeys[code];
  if (key) return { messageKey: key, dropUpload: dropsUpload.has(key) };
  return { messageKey: "saveFailed", dropUpload: false };
}

// fieldMessage is the text shown under a field for a reason from texts.js or the server.
export function fieldMessage(spec, reason) {
  if (reason === "too_long") return copy.textTooLong.replace("{max}", String(spec.maxLength));
  if (reason === "charset") {
    const charset = String(spec.allowedCharset ?? "").trim() || "latin_polish";
    const key = `textCharset_${charset}`;
    return Object.hasOwn(copy, key) ? copy[key] : copy.textCharset;
  }
  const key = textKeys[reason];
  return key ? copy[key] : copy.saveFailed;
}
