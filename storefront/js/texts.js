// The server's text rules for editable fields (domain.NormalizeText, validateOneText,
// validateCharset), mirrored so the customer sees a problem before saving. The server stays
// authoritative: blocked words are checked there only.

// Go's unicode.IsSpace, which strings.Fields splits on. JS \s adds U+FEFF and lacks U+0085.
const goSpace = /[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+/u;

export function normalizeText(s) {
  return String(s).normalize("NFC").split(goSpace).filter(Boolean).join(" ");
}

export const textLength = (s) => [...normalizeText(s)].length;

const isASCIIName = (c) => /^[A-Za-z0-9 -]$/.test(c);

const polishOnly = new Set([..."ąćęłńśźżĄĆĘŁŃŚŹŻ"]);

// Latin-1 Supplement and Latin Extended-A letters a print font has; lookalikes and letters
// that decompose into two (ŀ = l + middle dot) are refused, as on the server.
function isPrintableLatinLetter(c) {
  const r = c.codePointAt(0);
  if (r >= 0xc0 && r <= 0xff) return r !== 0xd7 && r !== 0xf7;
  if (r >= 0x100 && r <= 0x17f) return ![0x138, 0x149, 0x17f, 0x13f, 0x140].includes(r);
  return false;
}

const isLatin = (c) => isASCIIName(c) || (!polishOnly.has(c) && isPrintableLatinLetter(c));
const isLatinPolish = (c) => isLatin(c) || polishOnly.has(c);

const charsets = { ascii: isASCIIName, latin: isLatin, latin_polish: isLatinPolish, "": isLatinPolish };

export function charsetAllows(s, charset) {
  const name = String(charset ?? "").trim();
  if (!Object.hasOwn(charsets, name)) return false;
  const allows = charsets[name];
  for (const c of s) {
    if (/\p{Cc}/u.test(c) || !allows(c)) return false;
  }
  return true;
}

// strings.EqualFold compares one character at a time: a lower case that expands (İ → i̇) never
// matches. Go also folds ſ with s and ς with σ; the page does not (rare, the server decides).
const lowerOne = (c) => {
  const l = c.toLowerCase();
  return [...l].length === 1 ? l : c;
};
function equalFold(a, b) {
  const x = [...a];
  const y = [...b];
  return x.length === y.length && x.every((c, i) => c === y[i] || lowerOne(c) === lowerOne(y[i]));
}

export function validateText(spec, raw) {
  const value = normalizeText(raw);
  if (value === "") return { ok: false, reason: "missing" };
  const option = (spec.options ?? []).find((o) => equalFold(normalizeText(o), value));
  if (option !== undefined) return { ok: true, value: option };
  if (spec.role === "bottom_title" && !spec.allowCustom) return { ok: false, reason: "not_an_option" };
  if (spec.maxLength > 0 && [...value].length > spec.maxLength) return { ok: false, reason: "too_long" };
  if (!charsetAllows(value, spec.allowedCharset)) return { ok: false, reason: "charset" };
  return { ok: true, value };
}
