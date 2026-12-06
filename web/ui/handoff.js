"use strict";
// Receives a login from another node: the token arrives in the URL fragment,
// which never reaches any server log, and becomes this origin's cookie.
(async () => {
  const frag = new URLSearchParams(location.hash.slice(1));
  history.replaceState(null, "", location.pathname);
  const n = frag.get("n") || "/";
  const next = n.startsWith("/") && !n.startsWith("//") && !n.startsWith("/\\") ? n : "/";
  const msg = document.getElementById("msg");
  const body = JSON.stringify({ token: frag.get("t") || "" });
  // A login made a moment ago may not have reached this machine's policy yet:
  // retry a 401 for a few seconds before giving up.
  for (let wait = 250; wait <= 2000; wait *= 2) {
    try {
      const r = await fetch("/api/session", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Syncem": "1" },
        body,
      });
      if (r.ok) {
        location.replace(next);
        return;
      }
      if (r.status !== 401) break;
    } catch {}
    await new Promise((ok) => setTimeout(ok, wait));
  }
  msg.textContent = i18n("ui.could-not-transfer-the-sign-in-to-this-device");
  const a = document.createElement("a");
  a.href = "/login?next=" + encodeURIComponent(next);
  a.textContent = i18n("ui.sign-in-again");
  msg.after(a);
})();
