"use strict";
// Receives a login from another node: the token arrives in the URL fragment,
// which never reaches any server log, and becomes this origin's cookie.
(async () => {
  // The history entry keeps the login for a reload, which the language switch does.
  const login = location.hash.slice(1) || history.state || "";
  const frag = new URLSearchParams(login);
  history.replaceState(login, "", location.pathname);
  const n = frag.get("n") || "/";
  const next = n.startsWith("/") && !n.startsWith("//") && !n.startsWith("/\\") ? n : "/";
  const msg = document.getElementById("msg");

  // ask resolves with true when the person chooses to switch accounts.
  function ask(accounts) {
    const waiting = [...msg.childNodes];
    msg.textContent = i18n("handoff.question", accounts);
    msg.after(document.getElementById("ask").content.cloneNode(true));
    const form = msg.nextElementSibling;
    const change = form.querySelector(".link-btn");
    // A click meant for another window must not answer the question.
    let timer;
    const arm = () => {
      clearTimeout(timer);
      change.disabled = true;
      timer = setTimeout(() => { change.disabled = false; }, 1000);
    };
    arm();
    addEventListener("focus", arm);
    form.querySelector(".go").focus();
    return new Promise((answer) => {
      const done = (value) => {
        removeEventListener("focus", arm);
        form.remove();
        msg.replaceChildren(...waiting);
        answer(value);
      };
      form.addEventListener("submit", (event) => { event.preventDefault(); done(false); });
      change.addEventListener("click", () => done(true));
    });
  }

  let replace;
  // A login made a moment ago may not have reached this machine's policy yet:
  // retry a 401 for a few seconds before giving up.
  for (let wait = 250; wait <= 2000; wait *= 2) {
    try {
      let r;
      do {
        r = await fetch("/api/session", {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-Syncem": "1" },
          body: JSON.stringify({ token: frag.get("t") || "", replace }),
        });
        if (r.status === 409) {
          const accounts = await r.json();
          if (!await ask(accounts)) {
            location.replace("/");
            return;
          }
          replace = accounts.current;
        }
      } while (r.status === 409);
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
