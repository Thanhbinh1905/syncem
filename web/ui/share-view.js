"use strict";

// Shows what share-frame.js reports from the page in the frame. The page can
// send the same messages itself, so none of them opens anything: a link is only
// offered, for the reader to follow.
const pageFrame = () => document.querySelector(".share-frame");
const pageNote = (name, show = true) => {
  const note = document.querySelector(`[data-note="${name}"]`);
  if (note) note.hidden = !show;
  return note;
};

function offerLink(href) {
  let url;
  try {
    url = new URL(href);
  } catch {
    return;
  }
  if (!["http:", "https:"].includes(url.protocol)) return;
  const here = url.origin === location.origin;
  pageNote("other-file", here);
  const link = pageNote("link", !here).querySelector("a");
  link.href = url.href;
  link.title = url.href;
  link.querySelector("b").textContent = url.host;
}

addEventListener("message", (event) => {
  const frame = pageFrame();
  if (!frame || event.source !== frame.contentWindow) return;
  const { ready, missing, open } = event.data ?? {};
  if (ready) {
    frame.dataset.ready = "";
    pageNote("loading", false);
    pageNote("no-scripts", false);
  }
  if (missing) pageNote("missing");
  if (open) offerLink(open);
});

// A page without scripts never says it is ready. WebKit can deliver the message
// of one with scripts after the frame's load event.
document.addEventListener("load", (event) => {
  const frame = event.target;
  if (frame !== pageFrame()) return;
  pageNote("loading", false);
  setTimeout(() => frame === pageFrame() && !("ready" in frame.dataset) && pageNote("no-scripts"), 500);
}, true);
