"use strict";
// Receives a login from another node: the token arrives in the URL fragment,
// which never reaches any server log, and becomes this origin's cookie.
(async () => {
  const frag = new URLSearchParams(location.hash.slice(1));
  history.replaceState(null, "", location.pathname);
  const n = frag.get("n") || "/";
  const next = n.startsWith("/") && !n.startsWith("//") && !n.startsWith("/\\") ? n : "/";
  const msg = document.getElementById("msg");
  try {
    const r = await fetch("/api/session", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Syncem": "1" },
      body: JSON.stringify({ token: frag.get("t") || "" }),
    });
    if (r.ok) {
      location.replace(next);
      return;
    }
  } catch {}
  msg.textContent = "Không chuyển được đăng nhập sang máy này.";
  const a = document.createElement("a");
  a.href = "/login?next=" + encodeURIComponent(next);
  a.textContent = "Đăng nhập lại";
  msg.after(a);
})();
