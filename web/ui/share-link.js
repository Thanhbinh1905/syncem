"use strict";

// Runs in the frame that share-view.js lays over the text of an offered link.
const node = new URL(document.currentScript.src).origin;
Object.assign(document.querySelector("a").style, { position: "fixed", inset: 0, outlineOffset: "-2px" });

addEventListener("keydown", (event) => {
  if (event.key === "Escape") parent.postMessage({ close: true }, node);
});
