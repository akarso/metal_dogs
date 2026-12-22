import { test } from "node:test";
import assert from "node:assert/strict";
import { genreLabel, listGenres, templatesForGenre, badgesFor } from "../js/catalog.js";

const tpl = (id, genre) => ({ id, slug: id, title: id, genre, photoRequirements: {} });

test("genreLabel uses the Polish labels", () => {
  assert.equal(genreLabel("black_metal"), "Black metal");
  assert.equal(genreLabel("thrash"), "Thrash metal");
  assert.equal(genreLabel("death_metal"), "Death metal");
  assert.equal(genreLabel("punk"), "Punk");
});

test("genreLabel falls back to the code with spaces and a capital", () => {
  assert.equal(genreLabel("doom_metal"), "Doom metal");
  assert.equal(genreLabel("constructor"), "Constructor");
});

test("listGenres is distinct and sorted by Polish label", () => {
  const got = listGenres([tpl("a", "punk"), tpl("b", "black_metal"), tpl("c", "punk")]);
  assert.deepEqual(got, [
    { code: "black_metal", label: "Black metal" },
    { code: "punk", label: "Punk" },
  ]);
});

test("templatesForGenre keeps API order and only that genre", () => {
  const list = [tpl("a", "punk"), tpl("b", "thrash"), tpl("c", "punk")];
  assert.deepEqual(templatesForGenre(list, "punk").map((t) => t.id), ["a", "c"]);
  assert.deepEqual(templatesForGenre(list, "doom_metal"), []);
});

test("badgesFor lists pose, background, lighting", () => {
  assert.deepEqual(badgesFor({ pose: "head_front", backgroundHint: "plain", lightingHint: "even" }), [
    "Głowa z przodu",
    "Gładkie tło",
    "Równe światło",
  ]);
  assert.deepEqual(badgesFor({ pose: "head_angle" }), ["Głowa pod kątem"]);
  assert.deepEqual(badgesFor({ pose: "full_body_profile" }), ["Cała sylwetka z profilu"]);
  assert.deepEqual(badgesFor({ pose: "full_body_front" }), ["Cała sylwetka z przodu"]);
  assert.deepEqual(badgesFor({ lightingHint: "directional" }), ["Światło z boku"]);
  assert.deepEqual(badgesFor({ lightingHint: "harsh" }), ["Mocne światło"]);
});

test("badgesFor skips other and unknown values", () => {
  assert.deepEqual(badgesFor({ pose: "other", backgroundHint: "busy", lightingHint: "toString" }), []);
  assert.deepEqual(badgesFor(undefined), []);
});
