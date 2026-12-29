// The design's two pictures (S4): "Na koszulce" (the mockup) and "Grafika" (the artwork alone).
// Each picture keeps its own state (loading, loaded, failed). Preview links are signed for 60 s,
// so a picture that fails asks the design for fresh links once; a picture that fails again, or
// whose link came back unchanged, makes the preview say so and offer "Wczytaj ponownie".
// onArtwork(loaded) reports whether the artwork is on screen: approving needs it. Text via
// textContent.
import { copy } from "./copy.pl.js";

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

// createPreview: fresh() → Promise<design state | null> with new links; null means the view took
// the answer over (the design moved on or expired). isAlive() false once the view has gone.
export function createPreview({ fresh, isAlive, onArtwork = () => {} }) {
  const node = el("div", "preview");
  node.id = "preview";
  const status = el("p", "preview-status");
  status.id = "preview-status";
  status.setAttribute("role", "status");
  let refreshed = false; // fresh links were already fetched for this set of pictures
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
    const fig = el("figure", "preview-figure");
    fig.append(img, el("figcaption", "", caption));
    const pic = { fig, img, url: null, state: "idle" };
    img.addEventListener("load", () => settle(pic, "loaded"));
    img.addEventListener("error", () => settle(pic, "failed"));
    return pic;
  }
  const mockup = figure("preview-mockup", copy.previewMockup, copy.previewMockupAlt);
  const artwork = figure("preview-artwork", copy.previewArtwork, copy.previewArtworkAlt);
  const reload = el("button", "button button-secondary", copy.previewReload);
  reload.type = "button";
  reload.id = "preview-reload";
  reload.addEventListener("click", () => refresh());

  function setState(pic, state) {
    pic.state = state;
    if (pic === artwork) onArtwork(state === "loaded");
  }
  function settle(pic, state) {
    if (!shown || pic.state !== "loading") return; // a late event for a link no longer shown
    setState(pic, state);
    if (state === "failed") problem();
  }

  // setLinks loads the links that changed. An empty link is a failure, except the mockup's once
  // fresh links were tried: the server omits it when the job has none, and the artwork alone is
  // what gets approved. unchanged: a failed picture with the same link stays failed.
  function setLinks(s) {
    // The artwork is ink on transparency: show it on the tee's colour (black when unknown).
    artwork.fig.className = `preview-figure preview-on-${s.teeColour === "white" ? "white" : "black"}`;
    for (const [pic, url] of [
      [mockup, s.mockupUrl],
      [artwork, s.artworkUrl],
    ]) {
      pic.fig.hidden = false;
      if (!url) {
        pic.url = "";
        if (pic === mockup && refreshed) {
          pic.fig.hidden = true;
          setState(pic, "absent");
        } else {
          setState(pic, "failed");
        }
        continue;
      }
      // Compare with the link given, not img.src: the browser reads that back as absolute.
      if (pic.url !== url || pic.state === "idle") {
        pic.url = url;
        setState(pic, "loading");
        pic.img.src = url;
      }
    }
    problem();
  }

  // problem: a failed picture gets fresh links once, then the preview says it did not load.
  function problem() {
    if (!shown || busyRound === round) return;
    if (mockup.state !== "failed" && artwork.state !== "failed") return;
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
      s = undefined;
    }
    if (busyRound === mine) busyRound = -1;
    if (!isAlive() || !shown || mine !== round) return; // newer pictures since: not ours
    if (s === null) return; // the view followed the design instead
    if (!s) {
      problem();
      return;
    }
    setLinks(s);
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
        for (const pic of [mockup, artwork]) {
          pic.url = null;
          setState(pic, "idle");
        }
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
    artworkLoaded: () => artwork.state === "loaded",
  };
}
