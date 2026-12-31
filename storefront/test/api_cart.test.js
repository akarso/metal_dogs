import { test } from "node:test";
import assert from "node:assert/strict";
import { listTeeSizes, addToCart, ApiError } from "../js/api.js";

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

const variant = (id, sku) => ({ ID: id, SKU: sku, Name: sku, Attributes: {} });
const offer = (inStock, backorder = false) => ({ in_stock: inStock, backorder, amount: 8049, currency: "PLN" });

function catalog() {
  return {
    data: {
      variants: [
        variant("w-m", "MDOGS-TEE-WHT-M"),
        variant("b-xl", "MDOGS-TEE-BLK-XL"),
        variant("b-s", "MDOGS-TEE-BLK-S"),
        variant("old-m", "MDOGS-TEE-M"), // E1, no colour: never offered
        variant("b-m", "MDOGS-TEE-BLK-M"),
        variant("b-3xl", "MDOGS-TEE-BLK-3XL"),
        variant("lower", "mdogs-tee-blk-l"),
        variant("", "MDOGS-TEE-BLK-L"), // no id: cannot be added
      ],
      offers: { "w-m": offer(true), "b-xl": offer(false, true), "b-s": offer(true), "b-m": offer(false), "old-m": offer(true) },
    },
  };
}

test("listTeeSizes reads the tee's variants without credentials beyond the session", async () => {
  const r = recorder(200, catalog());
  await listTeeSizes({ teeColour: "black" }, r.fetchFn);
  const { url, init } = r.calls[0];
  assert.equal(url, "/api/v1/products/mdogs-tee/variants?limit=100");
  assert.equal(init.credentials, "same-origin");
  assert.equal(init.headers.Authorization, undefined);
});

test("listTeeSizes keeps the design's colour by SKU, in size order, with stock from the offers", async () => {
  const r = recorder(200, catalog());
  assert.deepEqual(await listTeeSizes({ teeColour: "black" }, r.fetchFn), [
    { variantId: "b-s", size: "S", inStock: true },
    { variantId: "b-m", size: "M", inStock: false },
    { variantId: "b-xl", size: "XL", inStock: true }, // backorder sells
    { variantId: "b-3xl", size: "3XL", inStock: false }, // no offer: not sellable
  ]);
});

test("listTeeSizes reads a design without a tee colour (before C8) as black, and white as white", async () => {
  assert.deepEqual(
    (await listTeeSizes({ teeColour: "" }, recorder(200, catalog()).fetchFn)).map((s) => s.variantId),
    ["b-s", "b-m", "b-xl", "b-3xl"],
  );
  assert.deepEqual(await listTeeSizes({ teeColour: "white" }, recorder(200, catalog()).fetchFn), [{ variantId: "w-m", size: "M", inStock: true }]);
});

test("listTeeSizes offers nothing for a colour it does not know", async () => {
  assert.deepEqual(await listTeeSizes({ teeColour: "red" }, recorder(200, catalog()).fetchFn), []);
});

test("listTeeSizes: 404 (tee not on sale) and a bad body are ApiErrors", async () => {
  await rejectsWith(listTeeSizes({ teeColour: "black" }, recorder(404, { error: { code: "not_found" } }).fetchFn), (err) => {
    assert.equal(err.status, 404);
  });
  await rejectsWith(listTeeSizes({ teeColour: "black" }, recorder(200, { data: {} }).fetchFn), (err) => {
    assert.equal(err.kind, "server");
  });
  const down = async () => {
    throw new TypeError("Failed to fetch");
  };
  await rejectsWith(listTeeSizes({ teeColour: "black" }, down), (err) => assert.equal(err.kind, "network"));
});

const auth = { designId: "d/1", ownerToken: "secret-tok" };

test("addToCart posts the variant with the bearer token, never in the URL", async () => {
  const r = recorder(200, { cart_url: "/cart" });
  assert.deepEqual(await addToCart({ ...auth, variantId: "b-m" }, r.fetchFn), { cartUrl: "/cart" });
  const { url, init } = r.calls[0];
  assert.equal(url, "/api/customizer/designs/d%2F1/add-to-cart");
  assert.equal(init.method, "POST");
  assert.equal(init.headers.Authorization, "Bearer secret-tok");
  assert.deepEqual(JSON.parse(init.body), { variant_id: "b-m" });
  assert.ok(!url.includes("secret-tok"));
});

test("addToCart keeps only a same-origin cart path", async () => {
  for (const [given, want] of [
    ["/cart?x=1", "/cart?x=1"],
    ["//evil.example/cart", "/cart"],
    ["/\\evil.example", "/cart"],
    ["javascript:alert(1)", "/cart"],
    [undefined, "/cart"],
  ]) {
    assert.deepEqual(await addToCart({ ...auth, variantId: "b-m" }, recorder(200, { cart_url: given }).fetchFn), { cartUrl: want }, String(given));
  }
});

test("addToCart refusals keep the status and code", async () => {
  await rejectsWith(addToCart({ ...auth, variantId: "b-m" }, recorder(409, { error: "conflict" }).fetchFn), (err) => {
    assert.equal(err.status, 409);
    assert.equal(err.code, "conflict");
  });
});
