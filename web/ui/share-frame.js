"use strict";

// Runs inside a viewed HTML file, before its own content, and tells
// share-view.js what the page around the frame cannot see.
const own = document.currentScript.src;
document.currentScript.remove();
const tell = (message) => parent.postMessage(message, location.origin);
const resolve = (href) => {
  try {
    return new URL(href, document.baseURI);
  } catch {
    return null;
  }
};
tell({ ready: true });

// The sandbox blocks links that leave the page, so share-view.js offers them.
for (const type of ["click", "auxclick"]) {
  addEventListener(type, (event) => {
    if (event.defaultPrevented || event.button > 1) return;
    const link = event.composedPath().find((node) => node instanceof Element && node.matches("a, area"));
    const href = link?.getAttribute("href") ?? link?.getAttribute("xlink:href");
    const url = href == null ? null : resolve(href);
    if (!url || !["http:", "https:"].includes(url.protocol)) return;
    event.preventDefault();
    // replace() adds no history entry, so Back still closes the viewer.
    if (url.href.split("#")[0] === location.href.split("#")[0]) location.replace(url);
    else tell({ open: url.href });
  });
}

addEventListener("keydown", (event) => {
  if (event.key === "Escape" && !event.defaultPrevented) tell({ close: true });
});

// Files next to the page need the session, which the page's requests never
// carry, so each request to this node is for a file that did not load.
new PerformanceObserver((list) => {
  if (list.getEntries().some(({ name }) => name !== own && resolve(name)?.origin === location.origin)) tell({ missing: true });
}).observe({ type: "resource", buffered: true });
