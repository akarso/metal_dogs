import { test } from "node:test";
import assert from "node:assert/strict";
import { inflateSync } from "node:zlib";
import { encodePNG } from "../e2e/png.mjs";

function chunks(buf) {
  const out = [];
  for (let at = 8; at < buf.length; ) {
    const len = buf.readUInt32BE(at);
    out.push({ type: buf.toString("latin1", at + 4, at + 8), data: buf.subarray(at + 8, at + 8 + len), crc: buf.readUInt32BE(at + 8 + len) });
    at += 12 + len;
  }
  return out;
}

test("encodePNG writes an RGB PNG of the given size", () => {
  const png = encodePNG(3, 2);
  assert.deepEqual([...png.subarray(0, 8)], [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
  const [ihdr, idat, iend] = chunks(png);
  assert.equal(ihdr.type, "IHDR");
  assert.equal(ihdr.data.readUInt32BE(0), 3);
  assert.equal(ihdr.data.readUInt32BE(4), 2);
  assert.equal(ihdr.data[8], 8); // bit depth
  assert.equal(ihdr.data[9], 2); // RGB
  assert.equal(idat.type, "IDAT");
  assert.equal(inflateSync(idat.data).length, (1 + 3 * 3) * 2); // filter byte + RGB per row
  assert.equal(iend.type, "IEND");
  assert.equal(iend.crc, 0xae426082); // the CRC every IEND chunk has
});
