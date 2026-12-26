"use strict";

// Shows what share-frame.js reports from the page in the frame. The page can
// send the same messages itself, so none of them opens anything: a link is only
// offered, for the reader to follow.
const linkScript = new URL("share-link.js", document.currentScript.src).href;
const pageFrame = () => document.querySelector(".share-frame");
const pageNote = (name, show = true) => {
  const note = document.querySelector(`[data-note="${name}"]`);
  if (note) note.hidden = !show;
  return note;
};

// A link that this page opens itself counts as same-site for services on
// sibling hosts, and carries their SameSite=Strict cookies. From a data: frame
// it is cross-site, like a link on any other page, so an invisible one over the
// text holds the link. WebKit sends the cookies from any other sandboxed frame.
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
  const text = pageNote("link", !here).querySelector(".page-link");
  text.querySelector("b").textContent = url.host;
  const link = document.createElement("a");
  link.target = "_blank";
  link.rel = "noopener noreferrer";
  link.href = link.title = url.href;
  link.ariaLabel = text.textContent;
  const script = document.createElement("script");
  script.src = linkScript;
  const frame = document.createElement("iframe");
  frame.sandbox = "allow-scripts allow-popups allow-popups-to-escape-sandbox";
  frame.title = text.textContent;
  frame.src = `data:text/html;charset=utf-8,${encodeURIComponent(`<!DOCTYPE html>${link.outerHTML}${script.outerHTML}`)}`;
  text.querySelector("iframe")?.remove();
  text.append(frame);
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
