// The design's two pictures (S4): "Na koszulce" (the mockup) and "Grafika" (the artwork alone).
// Each picture keeps its own state (loading, loaded, failed). Preview links are signed for 60 s,
// so a picture that fails asks the design for fresh links once; a picture that fails again, or
// whose link came back unchanged, makes the preview say so and offer "Wczytaj ponownie".
// onArtwork(loaded) reports whether the artwork is on screen: approving needs it. Each set of
// pictures gets new <img> elements, so a new result never shows the previous one while it
// loads. Text via textContent.
import { copy } from "./copy.pl.js";

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

// createPreview: fresh() → Promise<design state> with new links. accept(s, err) runs only for an
// answer that still belongs to the pictures on screen, and returns false when the view takes it
// over (the design moved on or expired). isAlive() false once the view has gone.
export function createPreview({ fresh, isAlive, onArtwork = () => {}, accept = () => true }) {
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
    const fig = el("figure", "preview-figure");
    const pic = { id, alt, fig, caption: el("figcaption", "", caption), img: null, url: null, state: "idle" };
    freshImg(pic);
    return pic;
  }
  // freshImg gives pic a new, empty <img>: events from the old one can no longer reach it.
  function freshImg(pic) {
    const img = el("img");
    img.id = pic.id;
    img.alt = pic.alt;
    img.decoding = "async";
    img.addEventListener("load", () => img === pic.img && settle(pic, "loaded"));
    img.addEventListener("error", () => img === pic.img && settle(pic, "failed"));
    pic.img = img;
    pic.url = null;
    pic.fig.replaceChildren(img, pic.caption);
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
    render();
  }
  function settle(pic, state) {
    if (!shown || pic.state !== "loading") return; // a late event for a link no longer shown
    setState(pic, state);
    if (state === "failed") problem();
  }

  // setLinks loads the links that changed. An empty artwork link is a failure; an empty mockup
  // link means none (the server omits it when the job has no mockup), and the artwork alone is
  // what gets approved. A failed picture whose link came back the same stays failed.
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
        if (pic === mockup) {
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
    if (!refreshed) refresh();
    else render();
  }

  // render: the failure with "Wczytaj ponownie", or "Wczytujemy podgląd…" while the artwork
  // (or fresh links) are on the way, or the pictures alone.
  function render() {
    if (!shown) return;
    const fetching = busyRound === round;
    const failed = refreshed && !fetching && (mockup.state === "failed" || artwork.state === "failed");
    if (failed) {
      status.textContent = copy.previewFailed;
      node.replaceChildren(mockup.fig, artwork.fig, status, reload);
      return;
    }
    const loading = fetching || artwork.state === "loading";
    status.textContent = loading ? copy.previewLoading : "";
    node.replaceChildren(mockup.fig, artwork.fig, ...(loading ? [status] : []));
  }

  async function refresh() {
    const mine = round;
    refreshed = true;
    busyRound = mine;
    render();
    let s;
    let err;
    try {
      s = await fresh();
    } catch (e) {
      err = e;
    }
    if (busyRound === mine) busyRound = -1;
    if (!isAlive() || !shown || mine !== round) return; // newer pictures since: not ours
    if (!accept(s, err)) return; // the view followed the design instead
    if (err) {
      render();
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
          freshImg(pic);
          pic.state = "idle";
        }
        onArtwork(false);
      }
      setLinks(s);
    },
    clear() {
      if (shown) round++;
      shown = false;
      given = null;
      node.replaceChildren();
    },
    artworkLoaded: () => shown && artwork.state === "loaded",
  };
}
