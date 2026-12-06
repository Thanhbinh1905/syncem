"use strict";
// Live theme preview: the page swaps its theme stylesheet and shows a bar with
// Apply and Cancel. The preview lasts while the user moves between this
// origin's pages, and nothing is saved until Apply.
(() => {
  const KEY = "syncem.themePreview";
  const link = document.getElementById("theme-css");
  const saved = { id: document.documentElement.dataset.theme, css: link.getAttribute("href"), color: meta("theme-color"), scheme: meta("color-scheme") };
  let bar = null;
  let worn = 0;

  function meta(name) {
    return document.querySelector(`meta[name="${name}"]`)?.getAttribute("content") || "";
  }
  function setMeta(name, value) {
    document.querySelector(`meta[name="${name}"]`)?.setAttribute("content", value);
  }

  // wear swaps the stylesheet once the new one has loaded, so the page never
  // shows unstyled. Only the latest call swaps; an older load drops its link.
  function wear(t) {
    const call = ++worn;
    document.documentElement.dataset.theme = t.id;
    setMeta("theme-color", t.color);
    setMeta("color-scheme", t.scheme);
    return new Promise((resolve) => {
      const current = document.getElementById("theme-css");
      if (current.getAttribute("href") === t.css) return resolve();
      const next = document.createElement("link");
      next.rel = "stylesheet";
      next.href = t.css;
      next.onload = next.onerror = () => {
        if (call === worn) {
          document.getElementById("theme-css").remove();
          next.id = "theme-css";
        } else {
          next.remove();
        }
        resolve();
      };
      current.after(next);
    });
  }

  function read() {
    try {
      return JSON.parse(sessionStorage.getItem(KEY) || "null");
    } catch {
      return null;
    }
  }

  function showBar(t) {
    bar?.remove();
    bar = document.createElement("div");
    bar.className = "preview-bar";
    bar.setAttribute("role", "region");
    bar.setAttribute("aria-label", i18n("theme.previewing", { 0: t.name }));
    const text = document.createElement("span");
    text.className = "preview-text";
    text.textContent = i18n("theme.previewing", { 0: t.name });
    const away = document.createElement("a");
    away.className = "preview-away";
    const onFiles = document.body.dataset.page === "files";
    away.href = onFiles ? "/__syncem/manage#account" : "/";
    away.textContent = onFiles ? i18n("theme.seeAccount") : i18n("theme.seeFiles");
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "btn small";
    cancel.textContent = i18n("theme.cancel");
    cancel.onclick = () => SyncemTheme.cancel();
    const apply = document.createElement("button");
    apply.type = "button";
    apply.className = "btn primary small";
    apply.textContent = i18n("theme.apply");
    apply.onclick = () => SyncemTheme.apply(apply);
    const buttons = document.createElement("span");
    buttons.className = "preview-buttons";
    buttons.append(cancel, apply);
    bar.append(text, away, buttons);
    document.body.append(bar);
  }

  window.SyncemTheme = {
    saved: () => saved.id,
    previewing: () => read()?.id || "",
    // preview tries a theme: t has id, name, css, color and scheme.
    async preview(t) {
      if (t.id === saved.id) return this.cancel();
      sessionStorage.setItem(KEY, JSON.stringify(t));
      showBar(t);
      await wear(t);
      document.dispatchEvent(new CustomEvent("syncem:theme"));
    },
    async cancel() {
      sessionStorage.removeItem(KEY);
      bar?.remove();
      bar = null;
      await wear(saved);
      document.dispatchEvent(new CustomEvent("syncem:theme"));
    },
    async apply(btn) {
      const t = read();
      if (!t) return;
      btn.disabled = true;
      try {
        const r = await fetch("/api/me/theme", {
          method: "PUT",
          headers: { "X-Syncem": "1", "Content-Type": "application/json" },
          body: JSON.stringify({ theme: t.id }),
        });
        if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
        sessionStorage.removeItem(KEY);
        location.reload();
      } catch (err) {
        btn.disabled = false;
        const toast = document.querySelector(".toast");
        toast.textContent = err.message;
        toast.classList.add("error");
        toast.hidden = false;
        setTimeout(() => (toast.hidden = true), 5000);
      }
    },
  };

  const pending = read();
  if (pending && pending.id !== saved.id) {
    showBar(pending);
    wear(pending);
  } else if (pending) {
    sessionStorage.removeItem(KEY);
  }
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && bar && !document.querySelector(".sheet:not([hidden]), .viewer:not([hidden])")) SyncemTheme.cancel();
  });
})();
