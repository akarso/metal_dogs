// Getting a phone photo within the upload limits. Phone cameras give 4032×3024 and more; the
// server takes at most 2048 px on each edge and 20 MiB, so larger photos are drawn smaller and
// sent as JPEG. Drawing an <img> applies the EXIF orientation in the supported browsers.

export const MAX_EDGE = 2048;
export const MIN_EDGE = 256;
export const MAX_BYTES = 20 * 1024 * 1024;
// Larger files are shrunk too: 20 MiB on a weak phone uplink outlasts the 120 s upload timeout.
export const SEND_MAX_BYTES = 5 * 1024 * 1024;
const JPEG_QUALITY = 0.9;
const sendAsIs = new Set(["image/jpeg", "image/png"]);

export function fitWithin(width, height, max = MAX_EDGE) {
  const scale = Math.min(1, max / Math.max(width, height));
  return { width: Math.max(1, Math.round(width * scale)), height: Math.max(1, Math.round(height * scale)) };
}

export function photoPlan({ width, height, bytes, type }) {
  if (Math.min(width, height) < MIN_EDGE) return "too_small";
  if (sendAsIs.has(type) && Math.max(width, height) <= MAX_EDGE && bytes <= SEND_MAX_BYTES) return "send";
  const fitted = fitWithin(width, height);
  return Math.min(fitted.width, fitted.height) < MIN_EDGE ? "too_small" : "shrink";
}

function readDataURL(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}

function loadImage(doc, src) {
  return new Promise((resolve, reject) => {
    const img = doc.createElement("img");
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("image did not decode"));
    img.src = src;
  });
}

function canvasBlob(canvas) {
  return new Promise((resolve, reject) => {
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error("canvas encode failed"))), "image/jpeg", JPEG_QUALITY);
  });
}

// preparePhoto returns what to upload and a data: URL to preview (the CSP allows no blob: images),
// or {error: "too_small" | "unreadable"}.
export async function preparePhoto(file, { doc = document } = {}) {
  let img;
  let dataUrl;
  try {
    dataUrl = await readDataURL(file);
    img = await loadImage(doc, dataUrl);
  } catch {
    return { error: "unreadable" };
  }
  const width = img.naturalWidth;
  const height = img.naturalHeight;
  const plan = photoPlan({ width, height, bytes: file.size, type: file.type });
  if (plan === "too_small") return { error: "too_small" };
  if (plan === "send") return { blob: file, dataUrl, width, height };
  const canvas = doc.createElement("canvas");
  try {
    const size = fitWithin(width, height);
    canvas.width = size.width;
    canvas.height = size.height;
    const ctx = canvas.getContext("2d");
    ctx.fillStyle = "#fff"; // JPEG has no transparency: a transparent PNG would turn black
    ctx.fillRect(0, 0, size.width, size.height);
    ctx.drawImage(img, 0, 0, size.width, size.height);
    const blob = await canvasBlob(canvas);
    return { blob, dataUrl: await readDataURL(blob), ...size };
  } catch {
    return { error: "unreadable" };
  } finally {
    // iOS Safari caps total canvas memory and frees it late: release this one now.
    canvas.width = 0;
    canvas.height = 0;
  }
}
