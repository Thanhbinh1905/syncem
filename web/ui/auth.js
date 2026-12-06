"use strict";

document.querySelectorAll(".eye").forEach((eye) => {
  const pw = eye.parentElement.querySelector("input");
  eye.addEventListener("click", () => {
    const show = pw.type === "password";
    pw.type = show ? "text" : "password";
    eye.setAttribute("aria-pressed", show);
    eye.setAttribute("aria-label", show ? i18n("auth.hidePassword") : i18n("auth.showPassword"));
    pw.focus();
  });
});

document.querySelectorAll('[role="tab"]').forEach((tab) => {
  tab.addEventListener("click", () => {
    document.querySelectorAll('[role="tab"]').forEach((t) => {
      const on = t === tab;
      t.setAttribute("aria-selected", on);
      document.getElementById(t.getAttribute("aria-controls")).hidden = !on;
    });
  });
});

// A member node: find the control and log in there.
const status = document.getElementById("remote-status");
if (status) {
  const urls = JSON.parse(status.dataset.controls || "[]") || [];
  const next = status.dataset.next || "/";
  const go = (base) => {
    location.href = base.replace(/\/$/, "") + "/login?to=" + encodeURIComponent(location.origin) + "&next=" + encodeURIComponent(next);
  };
  SyncemPaths.measure(urls.map((url) => ({ url })), "").then((live) => {
    if (live.length) {
      go(live[0].url);
      return;
    }
    status.textContent = urls.length
      ? i18n("ui.could-not-connect-to-the-control-device-try-one-of-the")
      : i18n("ui.this-device-has-not-received-information-from-the-cont");
    const list = document.getElementById("remote-routes");
    for (const u of urls) {
      const li = document.createElement("li");
      const a = document.createElement("a");
      a.href = u.replace(/\/$/, "") + "/login?to=" + encodeURIComponent(location.origin) + "&next=" + encodeURIComponent(next);
      a.textContent = u;
      li.append(a);
      list.append(li);
    }
    list.hidden = !urls.length;
  });
}
