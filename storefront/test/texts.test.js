import { test } from "node:test";
import assert from "node:assert/strict";
import { normalizeText, textLength, charsetAllows, validateText } from "../js/texts.js";

test("normalizeText is NFC, trimmed, with whitespace runs collapsed", () => {
  assert.equal(normalizeText("  Búrek \t  x "), "Búrek x");
  assert.equal(normalizeText("   "), "");
});

test("textLength counts code points of the normalized text", () => {
  assert.equal(textLength("🐶ab"), 3);
  assert.equal(textLength("  ą  b "), 3); // "ą b"
});

test("charset ascii: letters, digits, space and hyphen only", () => {
  assert.ok(charsetAllows("Rex-2 a", "ascii"));
  assert.ok(!charsetAllows("ó", "ascii"));
  assert.ok(!charsetAllows("a_b", "ascii"));
});

test("charset latin: Western letters, no Polish-only letters, no lookalikes", () => {
  for (const ok of ["ó", "Ā", "Müller", "Øyvind", "ß"]) assert.ok(charsetAllows(ok, "latin"), ok);
  for (const bad of ["ą", "Ł", "×", "÷", "ŀ", "Ŀ", "ĸ", "ŉ", "ſ", "\u0007", "ᴀ", "ａ"]) {
    assert.ok(!charsetAllows(bad, "latin"), JSON.stringify(bad));
  }
});

test("charset latin_polish (and empty) add the Polish letters", () => {
  for (const cs of ["latin_polish", "", " latin_polish "]) {
    assert.ok(charsetAllows("Łatka Źdźbło", cs), cs);
    assert.ok(!charsetAllows("ĸ", cs), cs);
    assert.ok(!charsetAllows("🐶", cs), cs);
    assert.ok(!charsetAllows("a\tb", cs), cs);
  }
});

test("an unknown charset refuses everything", () => {
  assert.ok(!charsetAllows("abc", "cyrillic"));
});

const name = { key: "dog_name", role: "top_name", maxLength: 5, allowedCharset: "latin_polish", options: [], allowCustom: false };
const title = {
  key: "bottom_title",
  role: "bottom_title",
  maxLength: 10,
  allowedCharset: "latin_polish",
  options: ["Kult Ciemnej Budy"],
  allowCustom: true,
};

test("validateText: empty is missing", () => {
  assert.deepEqual(validateText(name, "  "), { ok: false, reason: "missing" });
});

test("validateText: an option matches ignoring case and spacing, and is kept as written", () => {
  // Longer than maxLength: options are exempt from the custom-title checks.
  assert.deepEqual(validateText(title, " kult  ciemnej BUDY "), { ok: true, value: "Kult Ciemnej Budy" });
  assert.deepEqual(validateText({ ...title, allowCustom: false }, "KULT CIEMNEJ BUDY"), {
    ok: true,
    value: "Kult Ciemnej Budy",
  });
});

test("validateText: a custom bottom title without allow_custom is not_an_option", () => {
  assert.deepEqual(validateText({ ...title, allowCustom: false }, "Inny"), { ok: false, reason: "not_an_option" });
});

test("validateText: too_long is counted after normalizing", () => {
  assert.deepEqual(validateText(name, "Burek"), { ok: true, value: "Burek" });
  assert.deepEqual(validateText(name, "  Bu   rek "), { ok: false, reason: "too_long" });
  assert.deepEqual(validateText(name, "🐶🐶🐶🐶🐶🐶"), { ok: false, reason: "too_long" });
});

test("validateText: charset after length; combining accents are composed first", () => {
  assert.deepEqual(validateText(name, "🐶"), { ok: false, reason: "charset" });
  assert.deepEqual(validateText(name, "ą"), { ok: true, value: "ą" });
  assert.deepEqual(validateText({ ...name, allowedCharset: "ascii" }, "Łatka"), { ok: false, reason: "charset" });
});

// The server splits on Go's unicode.IsSpace (strings.Fields). JS \s differs on two characters.
test("normalizeText splits on Go's whitespace, not JS \\s", () => {
  assert.equal(normalizeText("\u0085Rex\u0085 Bury　"), "Rex Bury"); // NEL is space in Go
  assert.equal(normalizeText("﻿Rex"), "﻿Rex"); // BOM is not; the server refuses it as charset
  assert.deepEqual(validateText(name, "﻿Rex"), { ok: false, reason: "charset" });
});

// The server matches options with strings.EqualFold: one character at a time, no expansions.
test("validateText: option match folds one character at a time, like Go", () => {
  const t = { ...title, options: ["Straße"], allowCustom: false };
  assert.deepEqual(validateText(t, "STRAẞE"), { ok: true, value: "Straße" });
  const i = { ...title, options: ["i"], allowCustom: false };
  assert.deepEqual(validateText(i, "İ"), { ok: false, reason: "not_an_option" });
});

test("a charset named like an Object property refuses everything", () => {
  for (const cs of ["constructor", "toString", "__proto__", "hasOwnProperty"]) {
    assert.ok(!charsetAllows("abc", cs), cs);
  }
});
