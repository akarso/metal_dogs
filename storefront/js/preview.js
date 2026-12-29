// The design's two pictures (S4): "Na koszulce" (the mockup) and "Grafika" (the artwork alone).
// Preview links are signed for 60 s, so a picture that does not load asks the design for fresh
// links once; if that fails too it says so and offers "Wczytaj ponownie". Text via textContent.
import { copy } from "./copy.pl.js";

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

// createPreview: fresh() → Promise<design state> with new links; isAlive() false once the view
// has gone. show(s) renders s.mockupUrl and s.artworkUrl; clear() empties it.
export function createPreview({ fresh, isAlive }) {
  const node = el("div", "preview");
  node.id = "preview";
  const status = el("p", "preview-status");
  status.id = "preview-status";
  status.setAttribute("role", "status");
  let refreshed = false; // fresh links were already fetched for the links on show
  let shown = false;
  // Each show() after a clear() is a new set of pictures: a refresh answers only for its own.
  let round = 0;
  let busyRound = -1; // the round whose fresh links are being fetched
  let given = null; // the design last passed to show: the same one again keeps fresher links

  function figure(id, caption, alt) {
    const img = el("img");
    img.id = id;
    img.alt = alt;
    img.decoding = "async";
    img.addEventListener("error", failed);
    const fig = el("figure", "preview-figure");
    fig.append(img, el("figcaption", "", caption));
    return { fig, img, url: null };
  }
  const mockup = figure("preview-mockup", copy.previewMockup, copy.previewMockupAlt);
  const artwork = figure("preview-artwork", copy.previewArtwork, copy.previewArtworkAlt);
  const reload = el("button", "button button-secondary", copy.previewReload);
  reload.type = "button";
  reload.id = "preview-reload";
  reload.addEventListener("click", () => refresh());

  function setLinks(s) {
    // The artwork is ink on transparency: show it on the tee's colour (black when unknown).
    artwork.fig.className = `preview-figure preview-on-${s.teeColour === "white" ? "white" : "black"}`;
    for (const [pic, url] of [
      [mockup, s.mockupUrl],
      [artwork, s.artworkUrl],
    ]) {
      // Compare with the link given, not img.src: the browser reads that back as absolute.
      if (pic.url !== url) {
        pic.url = url;
        pic.img.src = url;
      }
    }
    if (!s.mockupUrl || !s.artworkUrl) failed();
  }

  function failed() {
    if (!shown || busyRound === round) return;
    if (!refreshed) {
      refresh();
      return;
    }
    status.textContent = copy.previewFailed;
    node.replaceChildren(mockup.fig, artwork.fig, status, reload);
  }

  async function refresh() {
    const mine = round;
    refreshed = true;
    busyRound = mine;
    status.textContent = "";
    node.replaceChildren(mockup.fig, artwork.fig);
    let s;
    try {
      s = await fresh();
    } catch {
      s = null;
    }
    if (busyRound === mine) busyRound = -1;
    if (!isAlive() || !shown || mine !== round) return; // newer pictures since: not ours
    if (!s) return failed();
    // Links signed within the same second come back unchanged: no new load, no second error.
    const same = s.mockupUrl === mockup.url && s.artworkUrl === artwork.url;
    setLinks(s);
    if (same) failed();
  }

  return {
    node,
    show(s) {
      if (shown && s === given) return;
      given = s;
      if (!shown) {
        shown = true;
        round++;
        refreshed = false;
        status.textContent = "";
        node.replaceChildren(mockup.fig, artwork.fig);
      }
      setLinks(s);
    },
    clear() {
      if (shown) round++;
      shown = false;
      given = null;
      node.replaceChildren();
    },
  };
}
