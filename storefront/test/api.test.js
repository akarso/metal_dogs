import { test } from "node:test";
import assert from "node:assert/strict";
import { listTemplates, ApiError } from "../js/api.js";

const respond = (status, body) => async () => ({
  ok: status >= 200 && status < 300,
  status,
  json: async () => (typeof body === "string" ? JSON.parse(body) : body),
});

test("listTemplates calls the same-origin list and maps the DTO", async () => {
  let calledWith;
  const fetchFn = async (url, init) => {
    calledWith = url;
    assert.equal(init.credentials, "same-origin");
    assert.ok(init.signal instanceof AbortSignal, "fetch must carry a timeout signal");
    return respond(200, {
      templates: [
        {
          id: "11111111-1111-1111-1111-111111111111",
          slug: "head-front-blackmetal",
          title: "Portret z przodu",
          genre: "black_metal",
          photo_requirements: { pose: "head_front", background_hint: "plain", lighting_hint: "even" },
        },
      ],
    })();
  };
  const got = await listTemplates(fetchFn);
  assert.equal(calledWith, "/api/customizer/templates");
  assert.deepEqual(got, [
    {
      id: "11111111-1111-1111-1111-111111111111",
      slug: "head-front-blackmetal",
      title: "Portret z przodu",
      genre: "black_metal",
      photoRequirements: { pose: "head_front", backgroundHint: "plain", lightingHint: "even" },
      textFields: [],
      teeColours: [],
    },
  ]);
});

test("text fields and tee colours are mapped; unusable rows are dropped", async () => {
  const got = await listTemplates(
    respond(200, {
      templates: [
        {
          id: "t1",
          genre: "punk",
          tee_colours: ["black", 7, "white"],
          text_fields: {
            editable: [
              { key: "dog_name", role: "top_name", max_length: 14, allowed_charset: "latin_polish" },
              {
                key: "bottom_title",
                role: "bottom_title",
                max_length: 30,
                allowed_charset: "latin",
                options: ["Kult", 3],
                allow_custom: true,
              },
              { role: "top_name" },
            ],
          },
        },
      ],
    }),
  );
  assert.deepEqual(got[0].teeColours, ["black", "white"]);
  assert.deepEqual(got[0].textFields, [
    { key: "dog_name", role: "top_name", maxLength: 14, allowedCharset: "latin_polish", options: [], allowCustom: false },
    { key: "bottom_title", role: "bottom_title", maxLength: 30, allowedCharset: "latin", options: ["Kult"], allowCustom: true },
  ]);
});

test("a missing title falls back to the slug", async () => {
  const got = await listTemplates(respond(200, { templates: [{ id: "x", slug: "s", genre: "punk" }] }));
  assert.equal(got[0].title, "s");
  assert.deepEqual(got[0].photoRequirements, { pose: "", backgroundHint: "", lightingHint: "" });
});

test("a rejected fetch is a network error", async () => {
  await assert.rejects(
    listTemplates(async () => {
      throw new TypeError("Failed to fetch");
    }),
    (err) => err instanceof ApiError && err.kind === "network",
  );
});

for (const [name, fn] of [
  ["500", respond(500, {})],
  ["404", respond(404, { error: "not_found" })],
  ["not JSON", respond(200, "<html>")],
  ["no templates array", respond(200, { templates: null })],
]) {
  test(`${name} is a server error`, async () => {
    await assert.rejects(listTemplates(fn), (err) => err instanceof ApiError && err.kind === "server");
  });
}

test("a timed-out or aborted fetch is a network error", async () => {
  for (const name of ["TimeoutError", "AbortError"]) {
    await assert.rejects(
      listTemplates(async () => {
        throw new DOMException("stalled", name);
      }),
      (err) => err instanceof ApiError && err.kind === "network",
    );
  }
});

test("the timeout signal fires on a stalled request", async () => {
  const stalled = (url, init) =>
    new Promise((_, reject) => init.signal.addEventListener("abort", () => reject(init.signal.reason)));
  await assert.rejects(
    listTemplates(stalled, { timeoutMs: 20 }),
    (err) => err instanceof ApiError && err.kind === "network" && err.cause?.name === "TimeoutError",
  );
});

test("rows without a string id or genre are dropped", async () => {
  const got = await listTemplates(
    respond(200, {
      templates: [
        { id: "", slug: "a", genre: "punk" },
        { slug: "b", genre: "punk" },
        { id: "c", slug: "c", genre: "" },
        { id: "d", slug: "d", genre: 7 },
        null,
        "x",
        { id: "e", slug: "e", title: "E", genre: "punk" },
      ],
    }),
  );
  assert.deepEqual(got.map((t) => t.id), ["e"]);
});

test("without AbortSignal.timeout (Safari 15.4-15.x) the request still times out", async (t) => {
  const original = AbortSignal.timeout;
  t.after(() => {
    AbortSignal.timeout = original;
  });
  delete AbortSignal.timeout;
  assert.equal(typeof AbortSignal.timeout, "undefined");
  const stalled = (url, init) =>
    new Promise((_, reject) => init.signal.addEventListener("abort", () => reject(init.signal.reason)));
  await assert.rejects(
    listTemplates(stalled, { timeoutMs: 20 }),
    (err) => err instanceof ApiError && err.kind === "network" && err.cause?.name === "TimeoutError",
  );
  // A normal answer still works and clears the fallback timer.
  const clear = t.mock.method(globalThis, "clearTimeout");
  const got = await listTemplates(respond(200, { templates: [{ id: "e", slug: "e", genre: "punk" }] }));
  assert.equal(got.length, 1);
  assert.equal(clear.mock.callCount(), 1, "fallback timer must be cleared");
});

test("a timeout while the body downloads is a network error, other bad bodies are server", async () => {
  for (const name of ["TimeoutError", "AbortError"]) {
    const fetchFn = async () => ({
      ok: true,
      status: 200,
      json: async () => {
        throw new DOMException("stalled body", name);
      },
    });
    await assert.rejects(listTemplates(fetchFn), (err) => err instanceof ApiError && err.kind === "network");
  }
  await assert.rejects(
    listTemplates(respond(200, "<html>")),
    (err) => err instanceof ApiError && err.kind === "server" && err.cause instanceof SyntaxError,
  );
});

test("dropped rows are counted in a warning without their contents", async (t) => {
  const warnings = [];
  t.mock.method(console, "warn", (...args) => warnings.push(args.join(" ")));
  await listTemplates(
    respond(200, {
      templates: [{ id: "", slug: "secret-slug", genre: "punk" }, { slug: "x", genre: "punk" }, { id: "e", genre: "punk" }],
    }),
  );
  assert.equal(warnings.length, 1);
  assert.match(warnings[0], /dropped 2 template row/);
  assert.doesNotMatch(warnings[0], /secret-slug/);
  warnings.length = 0;
  await listTemplates(respond(200, { templates: [{ id: "e", genre: "punk" }] }));
  assert.equal(warnings.length, 0);
});
