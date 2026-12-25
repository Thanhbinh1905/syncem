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

const keepFragment = (next) => next.includes("#") ? next : next + location.hash;
const loginNext = document.querySelector('form[action="/login"] input[name="next"]');
if (loginNext) loginNext.value = keepFragment(loginNext.value);

const signOut = document.getElementById("sign-out");
if (signOut) {
  signOut.addEventListener("submit", (event) => {
    event.preventDefault();
    SyncemPaths.signOut().catch((err) => {
      const error = signOut.querySelector(".error");
      error.textContent = i18n("ui.could-not-sign-out") + err.message;
      error.hidden = false;
    });
  });
}

// A member node: find the control and log in there.
const status = document.getElementById("remote-status");
if (status) {
  const urls = JSON.parse(status.dataset.controls || "[]") || [];
  const next = keepFragment(status.dataset.next || "/");
  const loginURL = (base) => base.replace(/\/$/, "") + "/login?to=" + encodeURIComponent(location.origin) + "&next=" + encodeURIComponent(next);
  SyncemPaths.reach(urls.map((url) => ({ url })), "").then((first) => {
    if (first) {
      location.href = loginURL(first.url);
      return;
    }
    status.textContent = urls.length
      ? i18n("ui.could-not-connect-to-the-control-device-try-one-of-the")
      : i18n("ui.this-device-has-not-received-information-from-the-cont");
    const list = document.getElementById("remote-routes");
    for (const u of urls) {
      const li = document.createElement("li");
      const a = document.createElement("a");
      a.href = loginURL(u);
      a.textContent = u;
      li.append(a);
      list.append(li);
    }
    list.hidden = !urls.length;
  });
}
