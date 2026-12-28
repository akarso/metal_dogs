import { test } from "node:test";
import assert from "node:assert/strict";
import { ApiError } from "../js/api.js";
import { uploadErrorKey, designErrorOutcome } from "../js/errors.js";

const server = (status, code = "", extra = {}) => new ApiError("server", "x", undefined, { status, code, ...extra });
const network = () => new ApiError("network", "x");

test("upload errors map to friendly message keys", () => {
  const rows = [
    [network(), "errorNetwork"],
    [server(413, "payload_too_large"), "photoTooLarge"],
    [server(415, "unsupported_media_type"), "photoUnsupported"],
    [server(422, "invalid_image"), "photoUnreadable"],
    [server(422, "dimensions_out_of_range"), "photoTooSmall"],
    [server(429, "too_many_requests"), "photoBusy"],
    [server(503, "unavailable"), "photoFailed"],
    [server(500, "internal_error"), "photoFailed"],
    [server(502), "photoFailed"],
    [new Error("not an api error"), "photoFailed"],
  ];
  for (const [err, key] of rows) assert.equal(uploadErrorKey(err), key, `${err.status} ${err.code}`);
});

test("design text errors land at their field", () => {
  const rows = [
    ["missing", "textMissing"],
    ["too_long", "textTooLong"],
    ["charset", "textCharset"],
    ["blocked_word", "textBlocked"],
    ["not_an_option", "textNotAnOption"],
  ];
  for (const [reason, key] of rows) {
    assert.deepEqual(designErrorOutcome(server(422, "invalid_texts", { field: "dog_name", reason })), {
      fieldKey: "dog_name",
      reason,
      messageKey: key,
      dropUpload: false,
    });
  }
});

test("design text errors without a usable field are a general failure", () => {
  for (const extra of [{ reason: "unknown_key" }, { field: "dog_name", reason: "fixed_key" }, { field: "x", reason: "new" }]) {
    assert.deepEqual(designErrorOutcome(server(422, "invalid_texts", extra)), { messageKey: "saveFailed", dropUpload: false });
  }
});

test("other design errors map to general messages", () => {
  const rows = [
    [network(), "errorNetwork", false],
    [server(422, "invalid_tee_colour", { reason: "unavailable" }), "teeUnavailable", false],
    [server(422, "template_unavailable"), "templateGone", false],
    [server(422, "upload_unavailable"), "photoExpired", true],
    [server(422, "upload_already_attached"), "photoExpired", true],
    [server(400, "bad_request"), "saveFailed", false],
    [server(503, "unavailable"), "saveFailed", false],
    [server(502), "saveFailed", false],
  ];
  for (const [err, key, drop] of rows) {
    assert.deepEqual(designErrorOutcome(err), { messageKey: key, dropUpload: drop }, `${err.status} ${err.code}`);
  }
});
