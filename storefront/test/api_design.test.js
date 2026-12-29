import { test } from "node:test";
import assert from "node:assert/strict";
import { uploadPhoto, createDesign, ApiError, UPLOAD_TIMEOUT_MS } from "../js/api.js";

// A fake XMLHttpRequest: the test decides when and how it finishes.
function fakeXHR() {
  const x = {
    upload: {},
    headers: {},
    opened: null,
    sent: undefined,
    timeout: 0,
    status: 0,
    responseText: "",
    responseHeaders: {},
    open(method, url) {
      x.opened = { method, url };
    },
    setRequestHeader(k, v) {
      x.headers[k] = v;
    },
    getResponseHeader(k) {
      return x.responseHeaders[k.toLowerCase()] ?? null;
    },
    send(body) {
      x.sent = body;
    },
    finish(status, body, headers = {}) {
      x.status = status;
      x.responseText = typeof body === "string" ? body : JSON.stringify(body);
      x.responseHeaders = headers;
      x.onload();
    },
  };
  return x;
}

const blob = () => new Blob([new Uint8Array([0xff, 0xd8, 0xff])], { type: "image/jpeg" });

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

test("uploadPhoto posts the file as multipart field file and reports progress", async () => {
  const x = fakeXHR();
  const seen = [];
  const p = uploadPhoto(blob(), { xhrFactory: () => x, onProgress: (f) => seen.push(f), filename: "dog.jpg" });
  assert.deepEqual(x.opened, { method: "POST", url: "/api/customizer/uploads" });
  assert.equal(x.timeout, UPLOAD_TIMEOUT_MS);
  assert.ok(x.sent instanceof FormData);
  const file = x.sent.get("file");
  assert.equal(file.name, "dog.jpg");
  assert.equal(file.size, 3);
  x.upload.onprogress({ lengthComputable: true, loaded: 50, total: 200 });
  x.upload.onprogress({ lengthComputable: false, loaded: 70, total: 0 });
  x.finish(201, { upload_id: "u1", width: 1024, height: 768, preview_url: "https://elsewhere/x" });
  assert.deepEqual(await p, { uploadId: "u1", width: 1024, height: 768 });
  assert.deepEqual(seen, [0.25]);
});

test("uploadPhoto: a server error carries status and code", async () => {
  const x = fakeXHR();
  const p = uploadPhoto(blob(), { xhrFactory: () => x });
  x.finish(429, { error: "too_many_requests" }, { "retry-after": "1" });
  await rejectsWith(p, (err) => {
    assert.equal(err.kind, "server");
    assert.equal(err.status, 429);
    assert.equal(err.code, "too_many_requests");
  });
});

test("uploadPhoto: a non-JSON error body is a server error with an empty code", async () => {
  const x = fakeXHR();
  const p = uploadPhoto(blob(), { xhrFactory: () => x });
  x.finish(502, "<html>Bad gateway</html>");
  await rejectsWith(p, (err) => {
    assert.equal(err.kind, "server");
    assert.equal(err.status, 502);
    assert.equal(err.code, "");
  });
});

test("uploadPhoto: 201 without an upload_id is a server error", async () => {
  const x = fakeXHR();
  const p = uploadPhoto(blob(), { xhrFactory: () => x });
  x.finish(201, { width: 1 });
  await rejectsWith(p, (err) => assert.equal(err.kind, "server"));
});

for (const ev of ["onerror", "ontimeout", "onabort"]) {
  test(`uploadPhoto: ${ev} is a network error`, async () => {
    const x = fakeXHR();
    const p = uploadPhoto(blob(), { xhrFactory: () => x });
    x[ev]();
    await rejectsWith(p, (err) => assert.equal(err.kind, "network"));
  });
}

const design = { templateId: "t1", uploadId: "u1", texts: { dog_name: "Burek" }, teeColour: "black" };
const respond = (status, body) => ({
  ok: status >= 200 && status < 300,
  status,
  headers: new Headers(),
  json: async () => (typeof body === "string" ? JSON.parse(body) : body),
});

test("createDesign posts the snake_case body same-origin and returns id and token", async () => {
  let call;
  const fetchFn = async (url, init) => {
    call = { url, init };
    return respond(201, { id: "d1", owner_token: "tok", status: "draft" });
  };
  assert.deepEqual(await createDesign(design, fetchFn), { designId: "d1", ownerToken: "tok" });
  assert.equal(call.url, "/api/customizer/designs");
  assert.equal(call.init.method, "POST");
  assert.equal(call.init.credentials, "same-origin");
  assert.equal(call.init.headers["Content-Type"], "application/json");
  assert.ok(call.init.signal instanceof AbortSignal);
  assert.deepEqual(JSON.parse(call.init.body), {
    template_id: "t1",
    upload_id: "u1",
    texts: { dog_name: "Burek" },
    tee_colour: "black",
  });
});

test("createDesign: invalid_texts carries field and reason", async () => {
  const fetchFn = async () => respond(422, { error: "invalid_texts", field: "bottom_title", reason: "blocked_word" });
  await rejectsWith(createDesign(design, fetchFn), (err) => {
    assert.equal(err.kind, "server");
    assert.equal(err.status, 422);
    assert.equal(err.code, "invalid_texts");
    assert.equal(err.field, "bottom_title");
    assert.equal(err.reason, "blocked_word");
  });
});

test("createDesign: a rejected fetch is a network error, a non-JSON body a server error", async () => {
  await rejectsWith(
    createDesign(design, async () => {
      throw new TypeError("Failed to fetch");
    }),
    (err) => assert.equal(err.kind, "network"),
  );
  await rejectsWith(
    createDesign(design, async () => respond(502, "<html>")),
    (err) => {
      assert.equal(err.kind, "server");
      assert.equal(err.status, 502);
      assert.equal(err.code, "");
    },
  );
});

test("createDesign: 201 without id or owner_token is a server error", async () => {
  await rejectsWith(
    createDesign(design, async () => respond(201, { id: "d1" })),
    (err) => assert.equal(err.kind, "server"),
  );
});

test("createDesign sends the owner token and takes a replay (200) as success", async () => {
  let sent;
  const fetchFn = async (url, init) => {
    sent = JSON.parse(init.body);
    return respond(200, { id: "d1", owner_token: "tok-1", status: "draft" });
  };
  assert.deepEqual(await createDesign({ ...design, ownerToken: "tok-1" }, fetchFn), { designId: "d1", ownerToken: "tok-1" });
  assert.equal(sent.owner_token, "tok-1");
});

test("a 200 without id or owner_token is a server error, as for 201", async () => {
  for (const body of [{ owner_token: "t" }, { id: "d1" }, { id: "", owner_token: "t" }]) {
    const fetchFn = async () => respond(200, body);
    await rejectsWith(createDesign(design, fetchFn), (err) => {
      assert.equal(err.kind, "server");
      assert.equal(err.status, 200);
    });
  }
});
