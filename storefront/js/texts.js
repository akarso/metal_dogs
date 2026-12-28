// The server's text rules for editable fields (domain.NormalizeText, validateOneText,
// validateCharset), mirrored so the customer sees a problem before saving. The server stays
// authoritative: blocked words are checked there only.

export function normalizeText(s) {
  return String(s).normalize("NFC").trim().split(/\s+/).filter(Boolean).join(" ");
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
  const allows = charsets[String(charset ?? "").trim()];
  if (!allows) return false;
  for (const c of s) {
    if (/\p{Cc}/u.test(c) || !allows(c)) return false;
  }
  return true;
}

const fold = (s) => normalizeText(s).toLowerCase();

export function validateText(spec, raw) {
  const value = normalizeText(raw);
  if (value === "") return { ok: false, reason: "missing" };
  const want = value.toLowerCase();
  const option = (spec.options ?? []).find((o) => fold(o) === want);
  if (option !== undefined) return { ok: true, value: option };
  if (spec.role === "bottom_title" && !spec.allowCustom) return { ok: false, reason: "not_an_option" };
  if (spec.maxLength > 0 && [...value].length > spec.maxLength) return { ok: false, reason: "too_long" };
  if (!charsetAllows(value, spec.allowedCharset)) return { ok: false, reason: "charset" };
  return { ok: true, value };
}
