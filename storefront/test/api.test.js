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
    },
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
