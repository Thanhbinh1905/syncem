"use strict";

// The shared page cannot open tabs itself: share-frame.js asks here. noopener
// cuts the new tab off from this page. This origin is refused, because a tab
// opened here would carry the visitor's session.
const frame = document.querySelector(".share-frame");
addEventListener("message", (event) => {
  if (event.source !== frame.contentWindow) return;
  let url;
  try {
    url = new URL(event.data.open);
  } catch {
    return;
  }
  if (!["http:", "https:"].includes(url.protocol) || url.origin === location.origin) return;
  open(url.href, "_blank", "noopener,noreferrer");
});
