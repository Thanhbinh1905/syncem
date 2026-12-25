"use strict";

// Runs inside a shared HTML file, before its own content. The sandbox blocks
// links that leave the page, so clicks on them go to share-view.js.
document.currentScript.remove();
for (const type of ["click", "auxclick"]) {
  addEventListener(type, (event) => {
    if (event.defaultPrevented || event.button > 1) return;
    const link = event.composedPath().find((node) => node instanceof Element && node.matches("a, area"));
    const href = link?.getAttribute("href") ?? link?.getAttribute("xlink:href");
    if (href == null) return;
    let url;
    try {
      url = new URL(href, document.baseURI);
    } catch {
      return;
    }
    if (!["http:", "https:"].includes(url.protocol)) return;
    if (url.href.split("#")[0] === location.href.split("#")[0]) return;
    event.preventDefault();
    parent.postMessage({ open: url.href }, location.origin);
  });
}
