// The design's owner token, minted here so a retried save can prove it is the same request
// (C3b, ADR-0007): 32 bytes from the browser's CSPRNG, base64url without padding. The server
// keeps only SHA-256 of the bytes.
export function newOwnerToken(crypto = globalThis.crypto) {
  const bytes = crypto.getRandomValues(new Uint8Array(32));
  let bin = "";
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
}
