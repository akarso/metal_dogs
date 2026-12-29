import { test } from "node:test";
import assert from "node:assert/strict";
import { startGeneration, getJob, getDesign, patchDesignPhoto, ApiError } from "../js/api.js";

const respond = (status, body, headers = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  headers: new Headers(headers),
  json: async () => (typeof body === "string" ? JSON.parse(body) : body),
});

function recorder(status, body, headers) {
  const calls = [];
  const fetchFn = async (url, init) => {
    calls.push({ url, init });
    return respond(status, body, headers);
  };
  return { calls, fetchFn };
}

async function rejectsWith(promise, check) {
  try {
    await promise;
  } catch (err) {
    assert.ok(err instanceof ApiError, `not an ApiError: ${err}`);
    check(err);
    return;
  }
  assert.fail("expected a rejection");
}

const auth = { designId: "d/1", ownerToken: "secret-tok" };

test("startGeneration posts with the bearer token and the idempotency key, never in the URL", async () => {
  const r = recorder(202, { job_id: "j1", design_id: "d/1", status: "queued", retry_after: 2 });
  assert.deepEqual(await startGeneration({ ...auth, key: "k-1" }, r.fetchFn), { jobId: "j1", status: "queued", retryAfter: 2 });
  const { url, init } = r.calls[0];
  assert.equal(url, "/api/customizer/designs/d%2F1/generate");
  assert.equal(init.method, "POST");
  assert.equal(init.credentials, "same-origin");
  assert.equal(init.headers.Authorization, "Bearer secret-tok");
  assert.equal(init.headers["Idempotency-Key"], "k-1");
  assert.ok(!url.includes("secret-tok"));
});

test("startGeneration errors carry code, retry_after and job_id", async () => {
  const cooldown = recorder(429, { error: "cooldown", retry_after: 17, job_id: "j0" }, { "Retry-After": "20" });
  await rejectsWith(startGeneration({ ...auth, key: "k" }, cooldown.fetchFn), (err) => {
    assert.equal(err.status, 429);
    assert.equal(err.code, "cooldown");
    assert.equal(err.retryAfter, 17); // the body wins over the header
    assert.equal(err.jobId, "j0");
  });
  const headerOnly = recorder(429, {}, { "Retry-After": "4" });
  await rejectsWith(startGeneration({ ...auth, key: "k" }, headerOnly.fetchFn), (err) => assert.equal(err.retryAfter, 4));
  const conflict = recorder(409, { error: "conflict", job_id: "j9" });
  await rejectsWith(startGeneration({ ...auth, key: "k" }, conflict.fetchFn), (err) => {
    assert.equal(err.code, "conflict");
    assert.equal(err.jobId, "j9");
    assert.equal(err.retryAfter, 0);
  });
  const network = async () => {
    throw new TypeError("offline");
  };
  await rejectsWith(startGeneration({ ...auth, key: "k" }, network), (err) => assert.equal(err.kind, "network"));
});

test("getJob reads status, terminal reason and retry_after", async () => {
  const r = recorder(200, { id: "j1", design_id: "d", status: "failed", attempt: 1, error_code: "not_monochrome", terminal_reason: "validation_failed", retry_after: 0 });
  assert.deepEqual(await getJob({ jobId: "j1", ownerToken: "t" }, r.fetchFn), {
    status: "failed",
    terminalReason: "validation_failed",
    errorCode: "not_monochrome",
    retryAfter: 0,
  });
  assert.equal(r.calls[0].url, "/api/customizer/generation-jobs/j1");
  assert.equal(r.calls[0].init.headers.Authorization, "Bearer t");
  const bad = recorder(200, { id: "j1" });
  await rejectsWith(getJob({ jobId: "j1", ownerToken: "t" }, bad.fetchFn), (err) => assert.equal(err.kind, "server"));
  const gone = recorder(404, { error: "not_found" });
  await rejectsWith(getJob({ jobId: "j1", ownerToken: "t" }, gone.fetchFn), (err) => assert.equal(err.code, "not_found"));
});

test("getDesign reads status, attempts left and cooldown", async () => {
  const r = recorder(200, { id: "d", status: "generation_failed", generation_attempts_remaining: 2, retry_after: 12, artwork_preview_url: "https://x" });
  assert.deepEqual(await getDesign(auth, r.fetchFn), { status: "generation_failed", attemptsRemaining: 2, retryAfter: 12 });
  assert.equal(r.calls[0].url, "/api/customizer/designs/d%2F1");
  assert.equal(r.calls[0].init.method, "GET");
});

test("patchDesignPhoto sends only upload_id and reads the design back", async () => {
  const r = recorder(200, { id: "d", status: "draft", generation_attempts_remaining: 1, retry_after: 0 });
  assert.deepEqual(await patchDesignPhoto({ ...auth, uploadId: "u2" }, r.fetchFn), { status: "draft", attemptsRemaining: 1, retryAfter: 0 });
  assert.equal(r.calls[0].init.method, "PATCH");
  assert.deepEqual(JSON.parse(r.calls[0].init.body), { upload_id: "u2" });
  const refused = recorder(409, { error: "invalid_transition" });
  await rejectsWith(patchDesignPhoto({ ...auth, uploadId: "u2" }, refused.fetchFn), (err) => assert.equal(err.code, "invalid_transition"));
});
