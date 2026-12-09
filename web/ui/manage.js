"use strict";
// The management page: account, users, machines and this machine's access.
// Account and administration live on the control; a member hands them over.

const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const D = JSON.parse(decodeBase64($("#manage-data").innerHTML.trim()));
const P = window.SyncemPaths;

const ICON = {
  more: '<path d="M12 4.3c.6 0 1 .4 1 1s-.5 1-1 1-1-.5-1-1 .4-1 1-1zM12 11c.6 0 1 .4 1 1s-.5 1-1 1-1-.5-1-1 .4-1 1-1zM12 17.7c.6 0 1 .4 1 1s-.5 1-1 1-1-.5-1-1 .4-1 1-1z"/>',
  copy: '<path d="M8.2 8.3c3.7-.3 7.4-.3 11.1 0 .3 3.7.3 7.4 0 11.1-3.7.3-7.4.3-11.1 0-.3-3.7-.3-7.4 0-11.1z"/><path d="M15.6 5.2c0-.5 0-1 .1-1.4-3.7-.3-7.4-.3-11.1 0-.3 3.7-.3 7.4 0 11.1l1.4.1"/>',
  close: '<path d="M6.2 6.1c4 3.8 7.8 7.8 11.7 11.8M17.9 6.2C13.9 10 10 14 6.1 17.9"/>',
  plus: '<path d="M12.1 5.2c-.2 4.6-.1 9.1.1 13.7M5.3 12.1c4.5-.2 9-.2 13.5.1"/>',
  out: '<path d="M13.6 4.4c2-.2 4-.2 6 .1.3 2 .3 4 0 6M19.3 4.7l-8.6 8.8M17.5 14.6c0 1.6 0 3.2-.2 4.8-4.3.3-8.6.3-12.8 0-.3-4.3-.3-8.6 0-12.9 1.6-.1 3.2-.2 4.8-.1"/>',
  share: '<path d="M12.1 15c-.2-3.9-.1-7.8.1-11.7M8 7.2l4.1-4 4.1 4.1M5.2 11.8c-.2 2.5-.2 5 .1 7.5 1 1.5 2.4 1.6 4 1.7 2.5.1 5 .1 7.4-.2 1.3-.2 2-1 2.1-2.4.2-2.2.1-4.4-.1-6.6"/>',
  user: '<path d="M12 11.6c2.1 0 3.6-1.6 3.6-3.7S14.1 4.3 12 4.3 8.4 5.8 8.4 7.9s1.5 3.7 3.6 3.7zM4.8 19.8c.6-3.6 3.6-5.6 7.2-5.6s6.7 2 7.3 5.7"/>',
  users: '<path d="M9.3 11.2c1.8 0 3.1-1.4 3.1-3.2S11.1 4.8 9.3 4.8 6.2 6.2 6.2 8s1.3 3.2 3.1 3.2zM3.4 19.4c.4-3.2 2.8-5 5.9-5s5.5 1.8 5.9 5M15.6 5.2c1.5.2 2.6 1.4 2.6 3s-1 2.7-2.5 3M17.4 14.5c1.9.5 3.1 2.1 3.3 4.8"/>',
  network: '<path d="M12 3.8c1.3 0 2.3 1 2.3 2.3s-1 2.3-2.3 2.3-2.3-1-2.3-2.3 1-2.3 2.3-2.3zM5.6 15.4c1.3 0 2.3 1 2.3 2.3S6.9 20 5.6 20s-2.3-1-2.3-2.3 1-2.3 2.3-2.3zM18.4 15.4c1.3 0 2.3 1 2.3 2.3S19.7 20 18.4 20s-2.3-1-2.3-2.3 1-2.3 2.3-2.3zM10.9 8.2l-4 7.3M13.1 8.2l4.1 7.3M8 17.8c2.7-.2 5.3-.2 8 0"/>',
  globe: '<path d="M12 3.6c4.7 0 8.4 3.7 8.4 8.4s-3.7 8.4-8.4 8.4S3.6 16.7 3.6 12 7.3 3.6 12 3.6zM3.9 12.2c5.4-.4 10.8-.4 16.2 0M12 3.8c-2.3 2.3-3.3 5.1-3.3 8.2s1 6 3.3 8.3M12 3.8c2.3 2.3 3.3 5.1 3.3 8.2s-1 6-3.3 8.3"/>',
  key: '<path d="M8.2 10.2c2.1 0 3.8 1.7 3.8 3.8s-1.7 3.8-3.8 3.8-3.8-1.7-3.8-3.8 1.7-3.8 3.8-3.8zM10.9 11.3l8.4-7M16.1 7l2.4 2.3M13.8 9l1.8 1.8"/>',
  drive: '<path d="M4.2 13.6c5.2-.3 10.4-.3 15.6 0 .3 1.9.3 3.8 0 5.7-5.2.3-10.4.3-15.6 0-.3-1.9-.3-3.8 0-5.7zM4.4 13.5 7 5.4c3.3-.3 6.7-.3 10 0l2.6 8.1M16.4 16.5h.1"/>',
  term: '<path d="M3.8 5.3c5.5-.3 11-.3 16.5 0 .3 4.5.3 9 0 13.4-5.5.3-11 .3-16.5 0-.3-4.4-.3-8.9 0-13.4zM7.4 9.6l3 2.5-3 2.6M12.6 15c1.4-.1 2.8-.1 4.2 0"/>',
  phone: '<path d="M7.4 3.6c3.1-.2 6.1-.2 9.2 0 .3 5.6.3 11.2 0 16.8-3.1.2-6.1.2-9.2 0-.3-5.6-.3-11.2 0-16.8zM11 17.4c.7-.1 1.3-.1 2 0"/>',
  mail: '<path d="M3.8 6.2c5.5-.3 11-.3 16.5 0 .3 3.9.3 7.7 0 11.6-5.5.3-11 .3-16.5 0-.3-3.9-.3-7.7 0-11.6zM4.2 6.6c2.5 2.3 5 4.2 7.8 6 2.8-1.8 5.3-3.7 7.8-6"/>',
  clock: '<path d="M12 3.7c4.6 0 8.3 3.7 8.3 8.3s-3.7 8.3-8.3 8.3S3.7 16.6 3.7 12 7.4 3.7 12 3.7zM12 7.6c-.1 1.6 0 3.2.1 4.7l3.1 2"/>',
  monitor: '<path d="M3.6 5.2c5.6-.4 11.2-.4 16.8 0 .3 3.4.3 6.8 0 10.2-5.6.4-11.2.4-16.8 0-.3-3.4-.3-6.8 0-10.2zM8.2 19.3c2.6-.2 5.1-.2 7.7 0M12 15.6v3.6"/>',
  server: '<path d="M4.2 4.6c5.2-.3 10.4-.3 15.6 0 .3 1.7.3 3.4 0 5.1-5.2.3-10.4.3-15.6 0-.3-1.7-.3-3.4 0-5.1zM4.2 14.3c5.2-.3 10.4-.3 15.6 0 .3 1.7.3 3.4 0 5.1-5.2.3-10.4.3-15.6 0-.3-1.7-.3-3.4 0-5.1zM7.6 7.2h.1M7.6 16.9h.1M12 9.9v4.4"/>',
  tailscale: '<path d="M6 6.1h.1M12 6h.1M18 6.1h.1M6 12h.1M12 12.1h.1M18 12h.1M12 18h.1M6 18.1h.1" stroke-width="3.2"/>',
  funnel: '<path d="M4.2 4.8c5.2-.3 10.4-.3 15.6 0l-5.8 7.4c.1 2.3.1 4.6-.1 6.9l-3.8 1.4c-.2-2.8-.2-5.5-.1-8.3z"/>',
  link: '<path d="M10.3 13.7c1.4 1.5 3.4 1.6 4.9.2l3-3c1.4-1.5 1.4-3.5 0-4.9s-3.5-1.4-4.9 0l-1.2 1.2M13.7 10.3c-1.4-1.5-3.4-1.6-4.9-.2l-3 3c-1.4 1.5-1.4 3.5 0 4.9s3.5 1.4 4.9 0l1.2-1.2"/>',
  pin: '<path d="M12 20.4c-3.4-3.7-5.6-7-5.6-9.9 0-3.2 2.5-5.7 5.6-5.7s5.6 2.5 5.6 5.7c0 2.9-2.2 6.2-5.6 9.9zM12 8.6c1 0 1.8.8 1.8 1.8s-.8 1.8-1.8 1.8-1.8-.8-1.8-1.8.8-1.8 1.8-1.8z"/>',
  tune: '<path d="M4.3 7.2c5.2-.2 10.3-.2 15.4 0M4.3 16.8c5.2-.2 10.3-.2 15.4 0M9.2 4.9v4.6M15 14.5v4.7"/>',
  pulse: '<path d="M3.6 12.4c1.6-.1 3.1-.1 4.7 0l2-5.6 3.4 10.6 2.1-5c1.4-.1 3-.1 4.6 0"/>',
  folder: '<path d="M3.8 6.4c2-.2 4-.2 6 0l1.6 2c2.9-.1 5.9-.1 8.8.1.3 3.4.3 6.8 0 10.2-5.5.3-11 .3-16.4 0-.3-4.1-.3-8.2 0-12.3z"/>',
  trash: '<path d="M5 7c4.7-.3 9.3-.3 14 0M9.4 6.8c0-1 .2-2 .5-2.8 1.4-.2 2.8-.2 4.2 0 .3.8.5 1.8.5 2.8M6.7 7.3c.3 4.2.6 8.4 1.1 12.6 2.8.3 5.6.3 8.4 0 .5-4.2.8-8.4 1.1-12.6"/>',
  chev: '<path d="M6.3 9.4c2.1 1.8 3.9 3.6 5.8 5.5 1.9-2 3.8-3.8 5.8-5.6"/>',
  palette: '<path d="M12.2 3.8c4.6 0 8.3 3.2 8.2 7.2-.1 2.6-2.1 4.1-4.5 4-1.6-.1-2.6.6-2.3 2 .3 1.1 1 1.6.8 2.6-.2.8-1 1.1-2.1 1-4.4-.3-8-3.9-8-8.4 0-4.8 3.6-8.4 7.9-8.4z"/><path d="M8.3 9.6h.1M11.3 7.3h.1M15.1 7.9h.1M7.9 13.3h.1" stroke-width="3"/>',
  info: '<path d="M12 3.7c4.6 0 8.3 3.7 8.3 8.3s-3.7 8.3-8.3 8.3S3.7 16.6 3.7 12 7.4 3.7 12 3.7zM12.1 11c-.1 1.8 0 3.6.1 5.4"/><path d="M12 7.7h.1" stroke-width="3"/>',
  lock: '<path d="M6.3 10.6c3.8-.3 7.6-.3 11.4 0 .3 3.1.3 6.2 0 9.3-3.8.3-7.6.3-11.4 0-.3-3.1-.3-6.2 0-9.3zM8.6 10.4c-.1-1.5-.1-2.9.3-4.2.5-1.4 1.7-2.2 3.1-2.2s2.6.8 3.1 2.2c.4 1.3.4 2.7.3 4.2M12 14.2v2.4"/>',
};
const svg = (name, cls = "") => `<svg viewBox="0 0 24 24"${cls ? ` class="${cls}"` : ""} data-icon="${name}" aria-hidden="true">${ICON[name]}</svg>`;
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

const TABS = [
  { id: "account", label: i18n("ui.account"), icon: "user", control: true },
  { id: "links", label: i18n("links.tab"), icon: "link" },
  { id: "users", label: i18n("ui.users"), icon: "users", admin: true, control: true },
  { id: "machines", label: i18n("ui.devices"), icon: "network", admin: true, control: true },
  { id: "access", label: i18n("ui.access"), icon: "globe", admin: true },
];
const allowed = (t) => !t.admin || D.admin;
const local = (t) => !t.control || D.control;

/* ---------- helpers ---------- */

async function call(method, url, body) {
  const opts = { method, headers: { "X-Syncem": "1" }, cache: "no-store" };
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  let r;
  try {
    r = await fetch(url, opts);
  } catch {
    throw new Error(i18n("ui.could-not-connect-to-the-device-try-again"));
  }
  if (r.status === 401) {
    location.href = "/login?next=" + encodeURIComponent(location.pathname + location.hash);
    throw new Error(i18n("ui.your-session-has-expired"));
  }
  if (r.status === 204) return null;
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(data.error || `${i18n("ui.error")} ${r.status}`);
  return data;
}

let toastTimer;
function toast(msg, error = false) {
  const t = $(".toast");
  t.textContent = msg;
  t.classList.toggle("error", error);
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.hidden = true), error ? 5000 : 2500);
}

function fmtSize(n) {
  if (!n) return "0 B";
  const u = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.min(u.length - 1, Math.floor(Math.log(n) / Math.log(1024)));
  const v = n / 1024 ** i;
  return (v >= 10 || i === 0 ? Math.round(v) : v.toFixed(1)) + " " + u[i];
}

function fmtAgo(unix) {
  if (!unix) return i18n("ui.never");
  const s = Math.round(Date.now() / 1000 - unix);
  if (s < 60) return i18n("ui.just-now");
  if (s < 3600) return `${Math.floor(s / 60)}${i18n("ui.minutes-ago")}`;
  if (s < 86400) return `${Math.floor(s / 3600)}${i18n("ui.hours-ago")}`;
  if (s < 30 * 86400) return `${Math.floor(s / 86400)}${i18n("ui.days-ago")}`;
  return new Date(unix * 1000).toLocaleDateString(document.documentElement.lang === "en" ? "en-US" : "vi-VN");
}

function fmtLeft(unix) {
  const s = unix - Date.now() / 1000;
  if (s <= 0) return i18n("ui.expired");
  if (s < 3600) return `${i18n("ui.in")}${Math.max(1, Math.floor(s / 60))}${i18n("ui.minutes")}`;
  if (s < 86400) return `${i18n("ui.in")}${Math.round(s / 3600)}${i18n("ui.hours")}`;
  return `${i18n("ui.in")}${Math.round(s / 86400)}${i18n("ui.days")}`;
}

const isLoopback = (u) => /^https?:\/\/(127\.|localhost|\[::1\])/.test(u);

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.append(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
  }
  toast(i18n("ui.copied"));
}

const copyBox = (value, label) => `
  <div class="copy">
    <div class="secret" data-copy-value>${esc(value)}</div>
    <button type="button" class="icon-btn" data-copy="${esc(value)}" aria-label="${i18n("ui.copy")} ${esc(label)}" title="${i18n("ui.copy")}">${svg("copy")}</button>
  </div>`;

const copyRow = (label, value) => `
  <div class="crow">
    <div class="crow-main"><span class="crow-l">${esc(label)}</span><span class="crow-v">${esc(value)}</span></div>
    <button type="button" class="icon-btn" data-copy="${esc(value)}" aria-label="${i18n("ui.copy")} ${esc(label)}" title="${i18n("ui.copy")}">${svg("copy")}</button>
  </div>`;

const count = (n) => `<span class="count${n ? "" : " zero"}">${n}</span>`;

const head = (icon, title, extra = "", tint = "") =>
  `<h2><span class="ico ${tint}">${svg(icon)}</span><span class="grow">${title}</span>${extra}</h2>`;

const folds = (() => {
  try {
    const v = JSON.parse(localStorage.getItem("syncem.folds") || "{}");
    return v && typeof v === "object" && !Array.isArray(v) ? v : {};
  } catch {
    return {};
  }
})();
function fold({ id, icon, title, meta = "", open = false, tint = "", body }) {
  const isOpen = id in folds ? folds[id] : open;
  return `
    <details class="section card fold" data-fold="${id}"${isOpen ? " open" : ""}>
      <summary><span class="ico ${tint}">${svg(icon)}</span><span class="fold-title"><span class="hl">${esc(title)}</span></span>${meta}${svg("chev", "chev")}</summary>
      <div class="fold-body">${body}</div>
    </details>`;
}
document.addEventListener("click", (e) => {
  const d = e.target.closest?.(".fold > summary")?.parentElement;
  if (d) d.dataset.touched = "1";
});
document.addEventListener("toggle", (e) => {
  const id = e.target.dataset?.fold;
  if (!id || !e.target.dataset.touched) return;
  folds[id] = e.target.open;
  try {
    localStorage.setItem("syncem.folds", JSON.stringify(folds));
  } catch {}
}, true);

// shq quotes a value for a POSIX shell.
const shq = (v) => `'${String(v).replace(/'/g, `'\\''`)}'`;

function bindCopy(el) {
  $$("[data-copy]", el).forEach((b) => (b.onclick = () => copyText(b.dataset.copy)));
}

async function busy(btn, fn) {
  btn.disabled = true;
  try {
    return await fn();
  } catch (err) {
    toast(err.message, true);
  } finally {
    btn.disabled = false;
  }
}

/* ---------- sheet ---------- */

let sheetClose = null;
function openSheet(html, { wide = false, onClose } = {}) {
  const sheet = $(".sheet");
  const back = $(".sheet-backdrop");
  sheet.classList.toggle("wide", wide);
  sheet.innerHTML = `<div class="sheet-scroll">${html}</div>`;
  sheet.hidden = back.hidden = false;
  sheetClose = () => {
    sheet.hidden = back.hidden = true;
    sheet.innerHTML = "";
    sheetClose = null;
    onClose?.();
  };
  back.onclick = () => sheetClose?.();
  bindCopy(sheet);
  $$("[data-cancel]", sheet).forEach((b) => (b.onclick = closeSheet));
  return sheet;
}
const closeSheet = () => sheetClose?.();
document.addEventListener("keydown", (e) => e.key === "Escape" && closeSheet());

function confirmSheet({ title, desc, confirm, danger = true }) {
  return new Promise((resolve) => {
    let yes = false;
    const sheet = openSheet(`
      <h3>${esc(title)}</h3>
      <p class="desc">${esc(desc)}</p>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.cancel.dismiss")}</button>
        <button type="button" class="btn ${danger ? "danger" : "primary"}" data-yes>${esc(confirm)}</button>
      </div>`, { onClose: () => resolve(yes) });
    $("[data-yes]", sheet).onclick = () => {
      yes = true;
      closeSheet();
    };
    $("[data-yes]", sheet).focus();
  });
}

function menuSheet(title, items) {
  const sheet = openSheet(`
    <div class="sheet-head"><div class="name">${esc(title)}</div></div>
    ${items.map((it, i) => `<button type="button" class="sheet-item${it.danger ? " danger" : ""}" data-i="${i}"><span class="hl">${esc(it.label)}</span></button>`).join("")}`);
  $$("[data-i]", sheet).forEach((b) => (b.onclick = () => {
    closeSheet();
    items[+b.dataset.i].run();
  }));
}

/* ---------- moving to another node ---------- */

async function goControl(tab) {
  const view = $("#view");
  view.innerHTML = `<section class="section card"><p class="lead"><span class="spin"></span>${i18n("ui.transferring-to-the-control-device")}</p></section>`;
  const b = await P.reach((D.control_urls || []).map((url) => ({ url, kind: "extra" })), D.control_node);
  if (!b) {
    view.innerHTML = `<section class="section card"><h2>${i18n("ui.can-t-reach-the-control-device")}</h2>
      <p class="lead">${i18n("ui.accounts-users-and-devices-are-managed-on-the-control")}</p>
      ${(D.control_urls || []).length ? `<ul class="items">${D.control_urls.map((u) => `<li class="item"><a class="link-btn" href="${esc(u)}/__syncem/manage#${tab}">${esc(u)}</a></li>`).join("")}</ul>` : ""}</section>`;
    return;
  }
  await P.handoff(b.url, "/__syncem/manage#" + tab);
}

/* ---------- tabs ---------- */

function current() {
  const hash = location.hash.slice(1);
  const id = hash === "access-relay" ? "access" : hash;
  const t = TABS.find((x) => x.id === id && allowed(x));
  if (t) return t;
  return TABS.find((x) => allowed(x) && local(x) && x.id !== "links") || TABS[0];
}

let stopTimers = [];
function render() {
  stopTimers.forEach((f) => f());
  stopTimers = [];
  closeSheet();
  const tab = current();
  $(".crumbs").innerHTML = TABS.filter(allowed).map((t) => {
    const far = !local(t);
    const cls = "tab" + (t.id === tab.id ? " current" : "");
    return `<a class="${cls}" href="#${t.id}" aria-label="${esc(t.label)}${far ? i18n("ui.open-on-control-device") : ""}"${far ? ` data-far="${t.id}" title="${i18n("ui.open-on")}${i18n("ui.device.control")}"` : ""}${t.id === tab.id ? ' aria-current="page"' : ""}>${svg(t.icon)}<span class="tab-l">${esc(t.label)}</span>${far ? svg("out", "far") : ""}${t.id === "access" ? '<span class="access-dot" hidden></span>' : ""}</a>`;
  }).join("");
  $$("[data-far]").forEach((a) => (a.onclick = (e) => {
    e.preventDefault();
    goControl(a.dataset.far);
  }));
  if (D.admin && tab.id !== "access") {
    const link = $('.tab[href="#access"]');
    let polling = false;
    const poll = async () => {
      if (polling) return;
      polling = true;
      const a = await call("GET", "/api/node/access").catch(() => null);
      polling = false;
      if (a && link.isConnected) paintAccessDot(a.status);
    };
    poll();
    const timer = setInterval(poll, 2500);
    stopTimers.push(() => clearInterval(timer));
  }
  document.title = `${tab.label} · syncem`;
  if (!local(tab)) {
    goControl(tab.id);
    return;
  }
  // Each render gets its own container: a page still loading after the user
  // switched tabs writes into a detached one and is never seen.
  const view = document.createElement("div");
  view.className = "view-in";
  $("#view").replaceChildren(view);
  view.innerHTML = `<section class="section card"><p class="lead"><span class="spin"></span>${i18n("ui.loading")}</p></section>`;
  PAGES[tab.id](view).catch((err) => {
    view.innerHTML = `<section class="section card"><h2>${i18n("ui.could-not-load")}</h2><p class="lead">${esc(err.message)}</p></section>`;
  });
}

/* ---------- account ---------- */

const kindName = (s) => (s.kind === "browser" ? i18n("ui.browser") : s.scopes?.length ? i18n("ui.scoped-token") : "Token");

async function pageAccount(view) {
  const [mine, nodes] = await Promise.all([call("GET", "/api/me/sessions"), call("GET", "/api/nodes")]);
  const browsers = mine.sessions.filter((s) => s.kind === "browser");
  const tokens = mine.sessions.filter((s) => s.kind !== "browser");
  const nodeName = (id) => nodes.nodes.find((n) => n.id === id)?.name || i18n("ui.removed-device");
  const sessionItem = (s) => `
    <li class="item">
      <div class="item-main">
        <div class="item-title">${esc(s.name || kindName(s))}${s.id === mine.current ? ` <span class="badge ok">${i18n("ui.this-session")}</span>` : ""}</div>
        <div class="item-sub">${esc(kindName(s))}</div>
        ${(s.scopes || []).map((g) => `<div class="item-sub">${esc(nodeName(g.node_id))}: /${esc(g.path === "." ? "" : g.path)} (${i18n(g.access === "read" ? "ui.permission.readOnly" : "ui.permission.readWrite")})</div>`).join("")}
        <div class="item-sub">${i18n("ui.used")}${esc(fmtAgo(s.last_seen || s.created))}${s.last_ip ? " · " + esc(s.last_ip) : ""}${s.expires ? " · " + esc(fmtLeft(s.expires)) : ""}</div>
      </div>
      <button type="button" class="link-btn danger" data-end="${esc(s.id)}">${s.id === mine.current ? i18n("ui.sign-out") : s.kind === "browser" ? i18n("ui.sign-out") : i18n("ui.revoke")}</button>
    </li>`;
  view.innerHTML = `
    <section class="section card hero">
      <span class="avatar" aria-hidden="true">${esc([...D.user][0] || i18n("ui.message"))}</span>
      <div class="hero-main">
        <h2>${i18n("ui.hello")}${esc(D.user)} ${D.admin ? '<span class="badge admin">admin</span>' : ""}</h2>
        <p class="lead">${D.admin ? i18n("ui.you-can-access-every-device-and-folder") : i18n("ui.you-can-access-folders-shared-by-an-admin")}</p>
      </div>
    </section>

    <div class="tiles">
      <button type="button" class="tile" id="pw-open"><span class="ico">${svg("key")}</span><span class="tile-t"><span class="hl">${i18n("ui.change-password")}</span></span><span class="tile-s">${i18n("ui.other-sessions-will-be-signed-out")}</span></button>
      <button type="button" class="tile" id="new-mount"><span class="ico yellow">${svg("drive")}</span><span class="tile-t"><span class="hl">${i18n("ui.mount-a-drive")}</span></span><span class="tile-s">${i18n("ui.mount-apps")}</span></button>
      <button type="button" class="tile" id="new-agent"><span class="ico green">${svg("term")}</span><span class="tile-t"><span class="hl">${i18n("ui.agent-token")}</span></span><span class="tile-s">${i18n("ui.for-cli-and-scripts")}</span></button>
    </div>

    <section class="section card">
      <h3>${i18n("device.connectLink")}</h3>
      <p class="hint">${i18n("device.connectHint")}</p>
      ${copyBox(D.connect_link, i18n("device.connectLink"))}
    </section>

    ${fold({ id: "acc-theme", icon: "palette", tint: "yellow", title: i18n("theme.title"), open: true,
      body: `<p class="hint">${i18n("theme.hint")}</p><div class="themes" data-themes><p class="lead"><span class="spin"></span>${i18n("ui.loading")}</p></div>` })}
    ${fold({ id: "acc-language", icon: "globe", title: i18n("lang.title"), meta: `<span class="badge">${esc(i18n("lang.name"))}</span>`,
      body: `<p class="hint">${i18n("lang.hint")}</p><ul class="items">${SyncemLanguage.list.map(({ code, name }) => `
        <li class="item">
          <div class="item-main"><div class="item-title"><span lang="${esc(code)}">${esc(name)}</span>${code === SyncemLanguage.current ? `<span class="badge ok">${i18n("lang.current")}</span>` : ""}</div></div>
          ${code === SyncemLanguage.current ? "" : `<button type="button" class="link-btn" data-lang-use="${esc(code)}">${i18n("lang.use")}</button>`}
        </li>`).join("")}</ul>` })}
    ${fold({ id: "acc-tokens", icon: "term", tint: "green", title: i18n("ui.active-tokens"), meta: count(tokens.length),
      body: tokens.length ? `<ul class="items">${tokens.map(sessionItem).join("")}</ul>` : `<p class="empty-line">${i18n("ui.no-tokens-yet")}</p>` })}
    ${fold({ id: "acc-devices", icon: "phone", title: i18n("ui.signed-in-devices"), meta: count(browsers.length), open: true,
      body: `<ul class="items">${browsers.map(sessionItem).join("")}</ul>` })}`;

  bindCopy(view);
  $("#pw-open").onclick = passwordSheet;
  $$("[data-end]", view).forEach((b) => (b.onclick = async () => {
    const s = mine.sessions.find((x) => x.id === b.dataset.end);
    const self = s.id === mine.current;
    const ok = await confirmSheet({
      title: self ? i18n("ui.sign-out-of-this-browser") : s.kind === "browser" ? i18n("ui.sign-out-this-device") : i18n("ui.revoke-this-token"),
      desc: s.kind === "browser" ? i18n("ui.the-device-will-need-to-sign-in-again") : i18n("ui.the-agent-or-drive-using-this-token-will-lose-access-i"),
      confirm: self || s.kind === "browser" ? i18n("ui.sign-out") : i18n("ui.revoke"),
    });
    if (!ok) return;
    busy(b, async () => {
      await call("DELETE", "/api/me/sessions/" + encodeURIComponent(s.id));
      if (self) location.href = "/login";
      else render();
    });
  }));
  $("#new-mount").onclick = () => tokenSheet("mount", nodes.nodes);
  $("#new-agent").onclick = () => tokenSheet("agent", nodes.nodes);
  $$("[data-lang-use]", view).forEach((b) => (b.onclick = () => busy(b, async () => {
    await call("PUT", "/api/me/language", { lang: b.dataset.langUse });
    location.reload();
  })));
  themesSection($("[data-themes]", view)).catch((err) => {
    $("[data-themes]", view).innerHTML = `<p class="lead">${esc(err.message)}</p>`;
  });
}

/* ---------- theme ---------- */

const previewOf = (t) => ({ id: t.id, name: t.name, css: t.css, color: t.theme_color, scheme: t.color_scheme });

const themeGuideLink = () => `<a class="theme-guide" href="https://github.com/Thanhbinh1905/syncem/blob/main/themes/template/README.md" target="_blank" rel="noopener noreferrer">${esc(i18n("theme.createOwn"))}${svg("out")}</a>`;

async function themesSection(box) {
  const data = await call("GET", "/api/themes");
  const draw = () => {
    const showing = SyncemTheme.previewing() || data.current;
    box.innerHTML = `
      <ul class="theme-list">${data.themes.map((t, i) => `
        <li class="theme-card${t.id === showing ? " showing" : ""}">
          <button type="button" class="theme-pick" data-i="${i}" aria-pressed="${t.id === showing}">
            <img class="theme-shot" src="${esc(t.preview)}" alt="${esc(i18n("theme.previewOf", { 0: t.name }))}" loading="lazy">
            <span class="theme-name"><span class="hl">${esc(t.name)}</span></span>
            <span class="theme-meta">${t.builtin ? i18n("theme.builtin") : esc(i18n("theme.by", { 0: t.author || t.repo }))}${t.version ? ` · ${esc(t.version)}` : ""}</span>
            ${t.id === data.current ? `<span class="badge ok">${i18n("theme.current")}</span>` : ""}
          </button>
          ${t.repo && data.can_install ? `<button type="button" class="icon-btn more" data-menu="${i}" aria-label="${esc(t.name)}" title="${esc(t.name)}">${svg("more")}</button>` : ""}
        </li>`).join("")}
      </ul>
      <div class="theme-actions">
        ${themeGuideLink()}
        ${data.can_install ? `<button type="button" class="btn small" data-install>${svg("plus")}${i18n("theme.install")}</button>` : ""}
      </div>`;
    $$("[data-i]", box).forEach((b) => (b.onclick = () => SyncemTheme.preview(previewOf(data.themes[+b.dataset.i]))));
    $$("[data-menu]", box).forEach((b) => (b.onclick = () => themeMenu(data.themes[+b.dataset.menu])));
    const inst = $("[data-install]", box);
    if (inst) inst.onclick = () => installSheet("");
  };
  draw();
  document.addEventListener("syncem:theme", draw);
  stopTimers.push(() => document.removeEventListener("syncem:theme", draw));
}

function themeMenu(t) {
  menuSheet(t.name, [
    { label: i18n("theme.checkUpdate"), run: () => installSheet(t.repo) },
    { label: i18n("theme.openRepo"), run: () => window.open("https://github.com/" + t.repo, "_blank", "noopener") },
    { label: i18n("theme.remove"), danger: true, run: async () => {
      const yes = await confirmSheet({ title: i18n("theme.removeTitle", { 0: t.name }), desc: i18n("theme.removeDesc"), confirm: i18n("theme.remove") });
      if (!yes) return;
      try {
        await call("DELETE", "/api/admin/themes/" + t.id.split("/").map(encodeURIComponent).join("/"));
        if (SyncemTheme.previewing() === t.id) await SyncemTheme.cancel();
        toast(i18n("theme.removed"));
        if (t.id === SyncemTheme.saved()) location.reload();
        else render();
      } catch (err) {
        toast(err.message, true);
      }
    } },
  ]);
}

function installSheet(repo) {
  const sheet = openSheet(`
    <h3>${i18n("theme.installTitle")}</h3>
    <p class="desc">${i18n("theme.installDesc")}</p>
    <form class="theme-repo">
      <label class="f"><span>${i18n("theme.repo")}</span><input name="repo" value="${esc(repo)}" placeholder="owner/syncem-theme" autocomplete="off" autocapitalize="off" spellcheck="false" required></label>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.cancel.dismiss")}</button>
        <button type="submit" class="btn primary">${i18n("theme.check")}</button>
      </div>
    </form>
    <div data-found></div>
    <div class="theme-actions">${themeGuideLink()}</div>`, { wide: true });
  const f = $("form", sheet);
  const found = $("[data-found]", sheet);
  f.onsubmit = (e) => {
    e.preventDefault();
    found.innerHTML = `<p class="lead"><span class="spin"></span>${i18n("theme.checking")}</p>`;
    busy($("button[type=submit]", f), async () => {
      try {
        showCandidate(found, await call("POST", "/api/admin/themes/inspect", { repo: f.repo.value }));
      } catch (err) {
        found.innerHTML = `<div class="warn-note" role="alert">${esc(err.message)}</div>`;
      }
    });
  };
  if (repo) f.requestSubmit();
  else f.repo.focus();
}

function showCandidate(box, c) {
  const ref = c.release ? i18n("theme.release", { 0: c.ref }) : i18n("theme.branch", { 0: c.ref });
  box.innerHTML = `
    <div class="theme-found">
      <img class="theme-shot" src="${esc(c.preview_image)}" alt="${esc(i18n("theme.previewOf", { 0: c.name }))}">
      <div class="theme-about">
        <div class="item-title">${esc(c.name)}${c.version ? ` <span class="badge">${esc(c.version)}</span>` : ""}</div>
        ${c.author ? `<div class="item-sub">${esc(i18n("theme.by", { 0: c.author }))}</div>` : ""}
        ${c.description ? `<p class="lead">${esc(c.description)}</p>` : ""}
        <ul class="facts-list">
          <li><a class="link-btn" href="${esc(c.repo_info.url)}" target="_blank" rel="noopener">${esc(c.repo_info.full_name)}</a></li>
          ${c.repo_info.description ? `<li>${esc(c.repo_info.description)}</li>` : ""}
          <li>${esc(i18n("theme.stars", { 0: c.repo_info.stars }))}${c.repo_info.license ? ` · ${esc(c.repo_info.license)}` : ""}</li>
          <li>${esc(ref)} · <code>${esc(c.commit.slice(0, 7))}</code></li>
        </ul>
      </div>
    </div>
    <p class="hint">${i18n("theme.safe")}</p>
    ${c.up_to_date ? `<div class="warn-note">${esc(i18n("theme.upToDate", { 0: c.name }))}</div>` : `
    <div class="sheet-buttons">
      <button type="button" class="btn" data-cancel>${i18n("ui.cancel.dismiss")}</button>
      <button type="button" class="btn primary" data-go>${c.update ? i18n("theme.update") : i18n("theme.confirm")}</button>
    </div>`}`;
  $$("[data-cancel]", box).forEach((b) => (b.onclick = closeSheet));
  const go = $("[data-go]", box);
  if (go) go.onclick = () => busy(go, async () => {
    await call("POST", "/api/admin/themes", { repo: c.repo, commit: c.commit, ref: c.ref, release: c.release });
    toast(i18n(c.update ? "theme.updated" : "theme.installed", { 0: c.name }));
    closeSheet();
    if (c.update && c.id === SyncemTheme.saved()) location.reload();
    else render();
  });
}

function passwordSheet() {
  const sheet = openSheet(`
    <h3>${i18n("ui.change-password")}</h3>
    <p class="desc">${i18n("ui.all-other-sessions-including-tokens-will-be-signed-out")}</p>
    <form>
      <input type="text" name="username" value="${esc(D.user)}" autocomplete="username" hidden>
      <label class="f"><span>${i18n("ui.current-password")}</span><input type="password" name="old" autocomplete="current-password" required></label>
      <label class="f"><span>${i18n("ui.new-password-at-least-8-characters")}</span><input type="password" name="new" autocomplete="new-password" minlength="8" required></label>
      <label class="f"><span>${i18n("ui.confirm-password")}</span><input type="password" name="confirm" autocomplete="new-password" minlength="8" required></label>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.cancel.dismiss")}</button>
        <button type="submit" class="btn primary">${i18n("ui.change")}</button>
      </div>
    </form>`);
  const f = $("form", sheet);
  f.old.focus();
  f.onsubmit = (e) => {
    e.preventDefault();
    if (f.new.value !== f.confirm.value) return toast(i18n("ui.the-new-passwords-do-not-match"), true);
    busy($("button[type=submit]", f), async () => {
      await call("POST", "/api/me/password", { old: f.old.value, new: f.new.value });
      toast(i18n("ui.password-changed"));
      closeSheet();
      render();
    });
  };
}

function nodeOptions(nodes, selected) {
  return nodes.map((n) => `<option value="${esc(n.id)}"${n.id === selected ? " selected" : ""}>${esc(n.name)}</option>`).join("");
}

function tokenSheet(kind, nodes) {
  const mount = kind === "mount";
  const sheet = openSheet(`
    <h3>${mount ? i18n("ui.mount-a-drive") : i18n("ui.agent-token")}</h3>
    <p class="desc">${i18n("token.portable")}</p>
    <form>
      <label class="f"><span>${i18n("ui.label")}</span><input name="name" placeholder="${mount ? i18n("ui.macbook-finder") : i18n("ui.my-agent")}" autocomplete="off"></label>
      <label class="f"><span>${i18n("token.expiry")}</span><select name="expiry">
        <option value="7d">${i18n("token.days7")}</option>
        <option value="30d">${i18n("token.days30")}</option>
        <option value="90d" selected>${i18n("token.days90")}</option>
        <option value="1y">${i18n("token.year1")}</option>
        <option value="never">${i18n("token.never")}</option>
      </select></label>
      <fieldset class="token-section">
        <legend>${i18n("token.access")}</legend>
        <label class="tick"><input type="radio" name="mode" value="all" checked> ${i18n("token.all")}</label>
        <label class="tick"><input type="radio" name="mode" value="limited"${nodes.length ? "" : " disabled"}> ${i18n("token.limited")}</label>
        <fieldset data-scope-editor hidden disabled>
          <div data-scopes></div>
          <button type="button" class="link-btn" data-add-scope>${svg("plus")}${i18n("token.addFolder")}</button>
        </fieldset>
      </fieldset>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.cancel.dismiss")}</button>
        <button type="submit" class="btn primary">${i18n("ui.create")}</button>
      </div>
    </form>`, { wide: true });
  const f = $("form", sheet);
  const editor = $("[data-scope-editor]", f);
  const rows = $("[data-scopes]", f);
  const add = $("[data-add-scope]", f);
  const submit = $("button[type=submit]", f);
  let issuing = false;
  const ready = () => (submit.disabled = issuing || (f.mode.value === "limited" && !rows.children.length));
  let next = 0;
  const addScope = (focus) => {
    const id = `token-folder-${++next}`;
    rows.insertAdjacentHTML("beforeend", `
      <div class="token-scope">
        <label class="f"><span>${i18n("token.machine")}</span><select name="scope-node">${nodeOptions(nodes, nodes.find((n) => n.self)?.id || nodes[0]?.id)}</select></label>
        <div class="token-folder">
          <label class="f"><span>${i18n("token.folder")}</span><input name="path" aria-describedby="${id}-status" placeholder="/Photos" required autocomplete="off" autocapitalize="off" spellcheck="false"></label>
          <ul class="token-suggestions" aria-label="${i18n("token.suggestions")}"></ul>
        </div>
        <label class="f"><span>${i18n("token.permission")}</span><select name="access"><option value="read">${i18n("ui.read-only")}</option><option value="write">${i18n("ui.read-and-write")}</option></select></label>
        <button type="button" class="icon-btn" data-remove-scope aria-label="${i18n("ui.remove-this-permission")}" title="${i18n("ui.remove-this-permission")}">${svg("close")}</button>
        <p class="hint" id="${id}-status" role="status">${i18n("token.folderHint")}</p>
      </div>`);
    const row = rows.lastElementChild;
    bindScopeLookup(row);
    $("[data-remove-scope]", row).onclick = () => {
      const nextFocus = row.nextElementSibling || row.previousElementSibling;
      row.remove();
      (nextFocus ? $("[name=path]", nextFocus) : add).focus();
      ready();
    };
    if (focus) $("[name=path]", row).focus();
    ready();
  };
  add.onclick = () => addScope(true);
  for (const radio of f.mode) radio.onchange = () => {
    const limited = f.mode.value === "limited";
    editor.hidden = editor.disabled = !limited;
    if (limited && !rows.children.length) addScope(false);
    ready();
  };
  f.onsubmit = (e) => {
    e.preventDefault();
    if (submit.disabled) return;
    const body = { name: f.name.value.trim(), kind, expiry: f.expiry.value };
    if (f.mode.value === "limited") {
      body.scopes = $$(".token-scope", rows).map((row) => ({
        node_id: $("[name=scope-node]", row).value,
        path: $("[name=path]", row).value.trim(),
        access: $("[name=access]", row).value,
      }));
    }
    const eligible = body.scopes ? nodes.filter((n) => body.scopes.some((s) => s.node_id === n.id)) : nodes;
    const selected = P.connectionNode(eligible, location.origin);
    issuing = true;
    busy(submit, async () => showToken(kind, await call("POST", "/api/me/tokens", body), selected)).finally(() => {
      issuing = false;
      ready();
    });
  };
}

function bindScopeLookup(row) {
  const input = $("[name=path]", row);
  const node = $("[name=scope-node]", row);
  const list = $(".token-suggestions", row);
  const status = $("[role=status]", row);
  const access = $("[name=access]", row);
  let timer, revision = 0;
  let result = "";
  const describe = () => {
    const key = result === "missing" ? (access.value === "write" ? "token.missingWrite" : "token.missingRead")
      : result === "exists" ? "token.folderExists" : result === "file" ? "token.folderIsFile"
      : result === "unknown" ? "token.folderUnavailable" : "token.folderHint";
    status.textContent = i18n(key);
    input.setCustomValidity(result === "file" ? i18n(key) : "");
  };
  const update = () => {
    const request = ++revision;
    clearTimeout(timer);
    result = "";
    describe();
    list.replaceChildren();
    const path = input.value.trim();
    timer = setTimeout(async () => {
      if (!row.isConnected) return;
      try {
        const query = new URLSearchParams({ node: node.value, path: path || "/" });
        const data = await call("GET", "/api/me/token-folders?" + query);
        if (request !== revision || !row.isConnected) return;
        for (const folder of data.folders) {
          const value = path && !path.startsWith("/") ? folder.slice(1) : folder;
          if (value === path) continue;
          const item = document.createElement("li");
          const button = document.createElement("button");
          button.type = "button";
          button.className = "link-btn";
          button.textContent = value;
          button.onclick = () => {
            input.value = value;
            input.focus();
            update();
          };
          item.append(button);
          list.append(item);
        }
        result = path ? data.status : "";
      } catch {
        if (request !== revision || !row.isConnected) return;
        result = "unknown";
      }
      describe();
    }, 150);
  };
  input.oninput = node.onchange = update;
  input.onfocus = () => { if (!input.value && !list.children.length) update(); };
  access.onchange = describe;
}

function showToken(kind, res, node) {
  if (kind === "mount") {
    const server = node?.self ? res.server : P.connectionAddrs(node, location.origin)[0]?.url || res.server;
    openSheet(`
      <h3>${i18n("manage.drive")} ${i18n("ui.of")}${esc(node?.name || i18n("ui.this-device"))}</h3>
      <div class="warn-note">${i18n("ui.this-token-is-shown-only-once-save-it-in-a-password-ma")}</div>
      <p class="kv">${i18n("ui.address")}</p>
      ${copyBox(server + "/dav/", i18n("ui.address"))}
      <p class="kv">${i18n("ui.username")}</p>${copyBox(res.user, i18n("ui.username"))}
      <p class="kv">${i18n("ui.password")}</p>${copyBox(res.token, "token")}
      <ul class="steps">
        <li><b>macOS:</b> ${i18n("ui.macos-finder-go-connect-to-server-k-paste")}${i18n("ui.address")}.</li>
        <li><b>Windows:</b> ${i18n("ui.windows-file-explorer-this-pc-map-network-drive-connec")}${i18n("ui.address")}.</li>
        <li>${i18n("ui.iphone-and-ipad-files-only-supports-smb-use-an-app-wit")}${i18n("ui.address")}${i18n("ui.for-this-device")}</li>
        <li>${i18n("ui.linux-files-other-locations-enter-davs-instead-of-http")}</li>
      </ul>
      <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>${i18n("ui.done")}</button></div>`, { wide: true, onClose: render });
    return;
  }
  openSheet(`
    <h3>${i18n("ui.agent-token")}</h3>
    <div class="warn-note">${i18n("ui.this-token-is-shown-only-once")}</div>
    ${copyBox(res.token, "token")}
    <p class="kv">${i18n("ui.for-use-with-the-syncem-cli-or-agent-skill")}</p>
    ${copyBox(`export SYNCEM_SERVER=${shq(res.server)}\nexport SYNCEM_TOKEN=${shq(res.token)}`, i18n("ui.environment-variables"))}
    <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>${i18n("ui.done")}</button></div>`, { wide: true, onClose: render });
}

/* ---------- users ---------- */

const UNITS = { MB: 1024 ** 2, GB: 1024 ** 3, TB: 1024 ** 4 };

function quotaParts(q) {
  if (!q) return ["", "GB"];
  for (const u of ["TB", "GB", "MB"]) {
    const v = q / UNITS[u];
    if (v >= 1 && Math.abs(v - Math.round(v * 100) / 100) < 1e-9) return [String(Math.round(v * 100) / 100), u];
  }
  return [String(Math.max(0.01, Math.round((q / UNITS.MB) * 100) / 100)), "MB"];
}

function grantRow(g, nodes) {
  const [qv, qu] = quotaParts(g.quota);
  return `
    <div class="grant" data-quota="${g.quota || 0}" data-qv="${esc(qv)}" data-qu="${qu}">
      <label class="f g-node"><span>${i18n("ui.device")}</span><select name="node">${nodeOptions(nodes, g.node_id)}</select></label>
      <label class="f g-path"><span>${i18n("ui.folder.label")}</span><input name="path" value="${esc(g.path && g.path !== "." ? "/" + g.path : "/")}" placeholder="/${i18n("ui.all-storage")}" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
      <label class="f g-access"><span>${i18n("ui.permission")}</span><select name="access"><option value="read"${g.access === "read" ? " selected" : ""}>${i18n("ui.read.action")}</option><option value="write"${g.access !== "read" ? " selected" : ""}>${i18n("ui.write.action")}</option></select></label>
      <label class="f g-quota"><span>${i18n("ui.limit")}</span><span class="quota"><input name="quota" type="number" min="0" step="any" inputmode="decimal" value="${esc(qv)}" placeholder="∞" title="${i18n("ui.leave-blank-for-unlimited")}${i18n("ui.limit")}"><select name="unit" aria-label="${i18n("ui.unit")}">${Object.keys(UNITS).map((u) => `<option${u === qu ? " selected" : ""}>${u}</option>`).join("")}</select></span></label>
      <button type="button" class="icon-btn" data-drop aria-label="${i18n("ui.remove-this-permission")}" title="${i18n("ui.remove-this-permission")}">${svg("close")}</button>
      <label class="tick g-links"><input type="checkbox" name="links"${g.links ? " checked" : ""}> ${i18n("links.grant.option")}</label>
    </div>`;
}

function grantsEditor(box, grants, nodes) {
  box.innerHTML = `<div class="grants"></div><button type="button" class="link-btn" data-add>${i18n("ui.add-folder")}</button>`;
  const list = $(".grants", box);
  const add = (g) => {
    list.insertAdjacentHTML("beforeend", grantRow(g, nodes));
    const row = list.lastElementChild;
    $("[data-drop]", row).onclick = () => row.remove();
  };
  grants.forEach(add);
  $("[data-add]", box).onclick = () => {
    add({ node_id: (nodes.find((n) => n.self) || nodes[0])?.id, path: ".", access: "write" });
    $(".grant:last-child input[name=path]", list).focus();
  };
  return () => $$(".grant", list).map((row) => {
    const qv = $("[name=quota]", row).value;
    const qu = $("[name=unit]", row).value;
    const q = parseFloat(qv);
    // An untouched field keeps the exact limit: the shown value may be rounded.
    const untouched = qv === row.dataset.qv && qu === row.dataset.qu;
    return {
      node_id: $("[name=node]", row).value,
      path: $("[name=path]", row).value.trim() || "/",
      access: $("[name=access]", row).value,
      quota: untouched ? +row.dataset.quota : q > 0 ? Math.round(q * UNITS[qu]) : 0,
      links: $("[name=links]", row).checked,
    };
  });
}

function grantText(g, nodes) {
  const n = nodes.find((x) => x.id === g.node_id);
  return `${n ? n.name : i18n("ui.removed-device")}: /${g.path === "." ? "" : g.path} (${g.access === "read" ? i18n("ui.read") : i18n("ui.write")}${g.quota ? `, ${i18n("ui.up-to")}` + fmtSize(g.quota) : ""}${g.links ? `, ${i18n("links.grant.short")}` : ""})`;
}

// inviteBases lists where an invitee can open the link, best guess first.
function inviteBases() {
  const order = { domain: 0, funnel: 1, relay: 1, tailscale: 2, extra: 3 };
  const list = (D.addrs || []).filter((a) => !isLoopback(a.url)).sort((a, b) => order[a.kind] - order[b.kind]);
  if (!list.some((a) => a.url === location.origin)) list.push({ url: location.origin, kind: "current" });
  return list;
}

function showLink(title, desc, token) {
  const bases = inviteBases();
  const link = (base) => `${base}/invite/${token}`;
  const sheet = openSheet(`
    <h3>${esc(title)}</h3>
    <p class="desc">${esc(desc)}</p>
    ${bases.length > 1 ? `<label class="f"><span>${i18n("ui.recipient-opens-with-address")}</span><select name="base">${bases.map((b) => `<option value="${esc(b.url)}">${esc(b.kind === "current" ? i18n("ui.current-address") : P.label(b.kind))}: ${esc(b.url)}</option>`).join("")}</select></label>` : ""}
    <div data-link>${copyBox(link(bases[0].url), i18n("ui.link"))}</div>
    <p class="hint" data-reach></p>
    <div class="sheet-buttons">
      ${navigator.share ? `<button type="button" class="btn" data-share>${svg("share")}${i18n("ui.send")}</button>` : ""}
      <button type="button" class="btn primary" data-cancel>${i18n("ui.done")}</button>
    </div>`, { wide: true, onClose: render });
  const sel = $("select[name=base]", sheet);
  const reach = (url) => {
    const kind = bases.find((b) => b.url === url)?.kind;
    $("[data-reach]", sheet).textContent = i18n("ui.this-link-works-once-and-expires-after-7-days") + (
      kind === "tailscale" ? i18n("ui.the-recipient-must-be-on-your-tailnet-to-open-it")
        : kind === "extra" || kind === "current" ? i18n("ui.the-recipient-must-be-able-to-reach-this-address")
          : i18n("ui.the-recipient-does-not-need-tailscale-but-must-be-able"));
  };
  reach(bases[0].url);
  if (sel) sel.onchange = () => {
    $("[data-link]", sheet).innerHTML = copyBox(link(sel.value), i18n("ui.link"));
    bindCopy(sheet);
    reach(sel.value);
  };
  const share = $("[data-share]", sheet);
  if (share) share.onclick = () => navigator.share({ title: "syncem", url: link(sel ? sel.value : bases[0].url) }).catch(() => {});
}

async function pageUsers(view) {
  const [users, invites, sessions, nodes] = await Promise.all([
    call("GET", "/api/admin/users"), call("GET", "/api/admin/invites"),
    call("GET", "/api/admin/sessions"), call("GET", "/api/admin/nodes"),
  ]);
  const N = nodes.nodes;
  const userItem = (u) => `
    <li class="item">
      <div class="item-main">
        <div class="item-title">${esc(u.name)}${u.id === D.user_id ? ` <span class="badge me">${i18n("ui.you")}</span>` : ""}${u.role === "admin" ? ' <span class="badge admin">admin</span>' : ""}${u.locked ? ` <span class="badge warn">${i18n("ui.locked")}</span>` : ""}</div>
        ${u.role === "admin" ? `<div class="item-sub">${i18n("ui.all-devices-and-folders")}</div>` : u.grants.length ? u.grants.map((g) => `<div class="item-sub">${esc(grantText(g, N))}</div>`).join("") : `<div class="item-sub">${i18n("ui.no-folders-shared")}</div>`}
      </div>
      <button type="button" class="icon-btn" data-user="${esc(u.id)}" aria-label="${i18n("ui.options-for")}${esc(u.name)}">${svg("more")}</button>
    </li>`;
  view.innerHTML = `
    <section class="section card">
      ${head("users", i18n("ui.users"), `<button type="button" class="btn primary small" id="invite">${svg("plus")}${i18n("ui.invite-user")}</button>`)}
      <ul class="items">${users.users.map(userItem).join("")}</ul>
    </section>
    ${fold({ id: "users-invites", icon: "mail", tint: "yellow", title: i18n("ui.pending-invitations"), meta: count(invites.invites.length), open: invites.invites.length > 0,
      body: invites.invites.length ? `<ul class="items">${invites.invites.map((i) => `
        <li class="item">
          <div class="item-main">
            <div class="item-title">${esc(i.name)}${i.user_id ? ` <span class="badge">${i18n("ui.reset-password")}</span>` : i.role === "admin" ? ' <span class="badge admin">admin</span>' : ""}</div>
            <div class="item-sub">${i18n("ui.created")}${esc(fmtAgo(i.created))} · ${esc(fmtLeft(i.expires))}</div>
          </div>
          <button type="button" class="link-btn danger" data-uninvite="${esc(i.id)}">${i18n("ui.cancel")}</button>
        </li>`).join("")}</ul>` : `<p class="empty-line">${i18n("ui.no-invitations")}</p>` })}
    ${fold({ id: "users-sessions", icon: "clock", title: i18n("ui.all-sessions"), meta: count(sessions.sessions.length),
      body: `<ul class="items">${sessions.sessions.map((s) => `
        <li class="item">
          <div class="item-main">
            <div class="item-title">${esc(s.user_name)} · ${esc(s.name || kindName(s))}</div>
            <div class="item-sub">${esc(kindName(s))} ·${i18n("ui.storage.used")}${esc(fmtAgo(s.last_seen || s.created))}${s.last_ip ? " · " + esc(s.last_ip) : ""}</div>
          </div>
          <button type="button" class="link-btn danger" data-kill="${esc(s.id)}">${i18n("ui.end")}</button>
        </li>`).join("")}</ul>` })}`;

  $("#invite").onclick = () => inviteSheet(N);
  $$("[data-user]", view).forEach((b) => (b.onclick = () => userMenu(users.users.find((u) => u.id === b.dataset.user), N)));
  $$("[data-uninvite]", view).forEach((b) => (b.onclick = () => busy(b, async () => {
    await call("DELETE", "/api/admin/invites/" + encodeURIComponent(b.dataset.uninvite));
    render();
  })));
  $$("[data-kill]", view).forEach((b) => (b.onclick = async () => {
    const s = sessions.sessions.find((x) => x.id === b.dataset.kill);
    const ok = await confirmSheet({ title: `${i18n("ui.end")}${i18n("ui.for")}${s.user_name}?`, desc: i18n("ui.the-device-or-agent-will-lose-access-immediately-on-ev"), confirm: i18n("ui.end") });
    if (ok) busy(b, async () => {
      await call("DELETE", "/api/admin/sessions/" + encodeURIComponent(s.id));
      render();
    });
  }));
}

function inviteSheet(nodes) {
  const sheet = openSheet(`
    <h3>${i18n("ui.invite-user")}</h3>
    <p class="desc">${i18n("ui.create-a-link-so-they-can-choose-their-own-password")}</p>
    <form>
      <div class="cols">
        <label class="f"><span>${i18n("ui.username")}</span><input name="name" required autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="em.yeu" pattern="[a-z0-9._\\-]{1,32}" title="${i18n("ui.lowercase-letters-digits-periods-hyphens-or-underscore")}"></label>
        <label class="f"><span>${i18n("ui.role")}</span><select name="role"><option value="member">${i18n("ui.member")}</option><option value="admin">${i18n("ui.admin-full-access")}</option></select></label>
      </div>
      <div data-grants-wrap><p class="kv">${i18n("ui.shared-folders")}</p><div data-grants></div></div>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.cancel.dismiss")}</button>
        <button type="submit" class="btn primary">${i18n("ui.create-link")}</button>
      </div>
    </form>`, { wide: true });
  const f = $("form", sheet);
  const read = grantsEditor($("[data-grants]", sheet), [{ node_id: (nodes.find((n) => n.self) || nodes[0])?.id, path: ".", access: "write" }], nodes);
  f.role.onchange = () => ($("[data-grants-wrap]", sheet).hidden = f.role.value === "admin");
  f.name.oninput = () => (f.name.value = f.name.value.toLowerCase());
  f.onsubmit = (e) => {
    e.preventDefault();
    busy($("button[type=submit]", f), async () => {
      const res = await call("POST", "/api/admin/invites", { name: f.name.value.trim(), role: f.role.value, grants: f.role.value === "admin" ? [] : read() });
      showLink(`${i18n("ui.invitation-link-for")}${res.invite.name}`, i18n("ui.send-this-link-to-the-invitee"), res.token);
    });
  };
}

function userMenu(u, nodes) {
  const me = u.id === D.user_id;
  const items = [];
  if (u.role !== "admin") items.push({ label: i18n("ui.edit-shared-folders"), run: () => grantsSheet(u, nodes) });
  items.push({ label: i18n("ui.create-a-password-reset-link"), run: async () => {
    try {
      const res = await call("POST", "/api/admin/invites", { user_id: u.id });
      showLink(`${i18n("ui.reset-password-for")}${u.name}`, i18n("ui.send-this-link-to-them-their-old-password-will-work-un"), res.token);
    } catch (err) {
      toast(err.message, true);
    }
  } });
  if (!me) {
    items.push({ label: u.role === "admin" ? i18n("ui.change-to-member") : i18n("ui.make-admin"), run: () => patchUser(u, { role: u.role === "admin" ? "member" : "admin" }, u.role === "admin" ? i18n("ui.changed-to-member") : i18n("ui.made-admin")) });
    items.push({ label: u.locked ? i18n("ui.unlock-account") : i18n("ui.lock-account"), run: async () => {
      if (!u.locked && !(await confirmSheet({ title: `${i18n("ui.lock")}${u.name}?`, desc: i18n("ui.they-will-be-signed-out-everywhere-and-cannot-sign-in"), confirm: i18n("ui.lock.action") }))) return;
      patchUser(u, { locked: !u.locked }, u.locked ? i18n("ui.account-unlocked") : i18n("ui.account-locked"));
    } });
    items.push({ label: i18n("ui.delete-account"), danger: true, run: async () => {
      if (!(await confirmSheet({ title: `${i18n("ui.delete")}${u.name}?`, desc: i18n("ui.their-account-permissions-and-sessions-will-be-deleted"), confirm: i18n("ui.delete.confirmAction") }))) return;
      try {
        await call("DELETE", "/api/admin/users/" + encodeURIComponent(u.id));
        toast(i18n("ui.deleted"));
        render();
      } catch (err) {
        toast(err.message, true);
      }
    } });
  }
  menuSheet(u.name, items);
}

async function patchUser(u, body, msg) {
  try {
    await call("PATCH", "/api/admin/users/" + encodeURIComponent(u.id), body);
    toast(msg);
    render();
  } catch (err) {
    toast(err.message, true);
  }
}

function grantsSheet(u, nodes) {
  const sheet = openSheet(`
    <h3>${i18n("ui.folders-for")}${esc(u.name)}</h3>
    <p class="desc">${i18n("ui.subfolders-inside-shared-folders-are-visible-too-no-en")}</p>
    <form>
      <div data-grants></div>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.cancel.dismiss")}</button>
        <button type="submit" class="btn primary">${i18n("ui.save")}</button>
      </div>
    </form>`, { wide: true });
  const read = grantsEditor($("[data-grants]", sheet), u.grants, nodes);
  $("form", sheet).onsubmit = (e) => {
    e.preventDefault();
    busy($("button[type=submit]", e.target), async () => {
      await call("PUT", `/api/admin/users/${encodeURIComponent(u.id)}/grants`, { grants: read() });
      toast(i18n("ui.saved"));
      closeSheet();
      render();
    });
  };
}

/* ---------- machines ---------- */

const ROUTE_ICON = { tailscale: "tailscale", funnel: "funnel", domain: "link", relay: "server", extra: "pin" };
const hostPort = (u) => { try { return new URL(u).host; } catch { return u; } };
const shortVia = (v) => v.replace(/:443$/, "");

function relaysOf(nodes) {
  const m = new Map();
  for (const n of nodes) {
    for (const a of n.addrs) {
      if (a.kind !== "relay") continue;
      // Members older than v2.1 do not say which server their relay is on.
      const key = a.via || i18n("ui.message") + hostPort(a.url);
      if (!m.has(key)) m.set(key, { key, via: a.via || "", users: [] });
      m.get(key).users.push({ node: n, url: a.url });
    }
  }
  return [...m.values()];
}

function nodeBox(n) {
  const host = n.id === D.control_node;
  const kinds = [...new Set(n.addrs.filter((a) => !isLoopback(a.url)).map((a) => a.kind))];
  const state = n.online ? i18n("ui.online.status") : i18n("ui.offline.status") + fmtAgo(n.last_seen);
  const warning = n.access_warning ? i18n("manage.access.nodeWarning") : "";
  const update = n.update ? i18n("manage.nodes.updateAvailable") : "";
  return `
    <button type="button" class="mbox${host ? " host" : ""}${n.online ? "" : " off"}" data-node="${esc(n.id)}" aria-label="${esc(n.name)}${n.self ? i18n("ui.connected.parenthetical") : ""}: ${esc(state)}. ${warning ? esc(warning) + ". " : ""}${update ? esc(update) + ". " : ""}${i18n("ui.view-details")}">
      <span class="mbox-top"><span class="ico${host ? " yellow" : ""}">${svg("monitor")}</span><span class="mbox-role">${host ? i18n("ui.device.controlLabel") : i18n("ui.device.memberLabel")}</span>${warning ? `<span class="access-warning-icon" title="${esc(warning)}" aria-hidden="true">⚠</span>` : ""}<span class="dot${n.online ? " on" : ""}"></span></span>
      <span class="mbox-name">${esc(n.name)}</span>
      <span class="mbox-sub">${esc(state)}</span>
      ${n.self || update ? `<span class="mbox-badges">
        ${n.self ? `<span class="badge me">${i18n("ui.connected")}</span>` : ""}
        ${update ? `<span class="badge admin" data-update-available>${esc(update)}</span>` : ""}
      </span>` : ""}
      ${kinds.length ? `<span class="mbox-routes">${kinds.map((k) => `<span class="rchip" title="${esc(P.label(k))}">${svg(ROUTE_ICON[k] || "pin")}</span>`).join("")}</span>` : ""}
    </button>`;
}

function relayBox(r, i) {
  const count = r.users.length;
  const devices = esc(count === 1 ? i18n("manage.relay.deviceCount.one", { count }) : i18n("manage.relay.deviceCount.other", { count }));
  return `
    <button type="button" class="mbox relay" data-relay="${i}" aria-label="${i18n("ui.relay")} ${esc(r.via ? shortVia(r.via) : "")}: ${devices}. ${i18n("ui.view-details")}">
      <span class="mbox-top"><span class="ico">${svg("server")}</span><span class="mbox-role">${i18n("ui.relay")}</span></span>
      <span class="mbox-name">${esc(r.via ? shortVia(r.via) : i18n("ui.unknown"))}</span>
      <span class="mbox-sub">${devices}</span>
    </button>`;
}

function wires(dg, nodes, relays, animate) {
  const svgEl = $(".wires", dg);
  svgEl.setAttribute("viewBox", `0 0 ${dg.clientWidth} ${dg.clientHeight}`);
  // Layout offsets ignore the boxes' entrance transforms, so the ends stay put.
  const at = (el, side, frac = 0.5) => {
    let x = 0, y = 0;
    for (let e = el; e && e !== dg; e = e.offsetParent) {
      x += e.offsetLeft;
      y += e.offsetTop;
    }
    return { x: x + el.offsetWidth * frac, y: side === "top" ? y : y + el.offsetHeight };
  };
  const curve = (a, b) => {
    const dy = Math.max(18, (b.y - a.y) * 0.55);
    return `M${a.x.toFixed(1)} ${a.y.toFixed(1)} C${a.x.toFixed(1)} ${(a.y + dy).toFixed(1)} ${b.x.toFixed(1)} ${(b.y - dy).toFixed(1)} ${b.x.toFixed(1)} ${b.y.toFixed(1)}`;
  };
  const box = (el) => {
    const top = at(el, "top", 0), end = at(el, "bottom", 1);
    return { left: top.x, right: end.x, top: top.y, bottom: end.y };
  };
  const cards = $$(".mbox:not(.relay)", dg).map((el) => ({ el, ...box(el) }));
  const route = (el, to, frac, pad) => {
    const a = at(el, "bottom", frac);
    const between = cards.filter((c) => c.el !== el && c.top > a.y - 1 && c.bottom < to.top);
    if (!between.length) return { a, x: a.x };
    const top = Math.min(...between.map((c) => c.top)), bottom = Math.max(...between.map((c) => c.bottom));
    const ideal = (a.x + (to.left + to.right) / 2) / 2;
    const taken = between.map((c) => [c.left - pad, c.right + pad]).sort((p, q) => p[0] - q[0]);
    const free = [];
    let x = -pad;
    for (const [l, r] of taken) {
      if (l > x) free.push([x, l]);
      x = Math.max(x, r);
    }
    free.push([x, dg.clientWidth + pad]);
    const gx = free.map(([l, r]) => Math.min(Math.max(ideal, l), r)).reduce((p, q) => (Math.abs(q - ideal) < Math.abs(p - ideal) ? q : p));
    const own = box(el);
    const under = gx > own.left && gx < own.right;
    const s = under
      ? { x: Math.min(Math.max(gx, own.left + 18), own.right - 18), y: own.bottom }
      : { x: gx < own.left ? own.left : own.right, y: own.top + (own.bottom - own.top) * 0.62 };
    return { a: s, x: gx, gap: { top, bottom }, under };
  };
  const f = (n) => n.toFixed(1);
  const path = (w, b) => {
    const { a, x, gap } = w;
    if (!gap) return curve(a, b);
    const dy = Math.max(18, (gap.top - a.y) * 0.6), dy2 = Math.max(18, (b.y - gap.bottom) * 0.55);
    return `M${f(a.x)} ${f(a.y)} C${f(w.under ? a.x : x)} ${f(w.under ? a.y + dy : a.y)} ${f(x)} ${f(gap.top - dy)} ${f(x)} ${f(gap.top)} L${f(x)} ${f(gap.bottom)} ` +
      `C${f(x)} ${f(gap.bottom + dy2)} ${f(b.x)} ${f(b.y - dy2)} ${f(b.x)} ${f(b.y)}`;
  };
  const out = [];
  const host = $(".mbox.host", dg);
  if (host) {
    const members = nodes
      .filter((n) => n.id !== D.control_node)
      .map((n) => ({ n, el: $(`[data-node="${CSS.escape(n.id)}"]`, dg) }))
      .filter(({ el }) => el)
      .map(({ n, el }) => ({ n, el, end: at(el, "top") }))
      .sort((p, q) => p.end.x - q.end.x);
    members.forEach(({ n, el, end }, i) => {
      const d = path(route(host, box(el), (i + 1) / (members.length + 1), 4), end);
      const draw = n.online && animate;
      out.push(`<path class="wire${draw ? " draw" : n.online ? "" : " off"}" d="${d}"${draw ? ' pathLength="1"' : ""}/>`);
      if (n.online) out.push(`<path class="wire-flow" d="${d}" pathLength="100"/>`);
    });
  }
  relays.forEach((r, ri) => {
    const rel = $(`[data-relay="${ri}"]`, dg);
    if (!rel) return;
    const to = box(rel);
    // Ends are spread along the relay in the order the wires arrive, so they never cross there.
    const ways = r.users
      .map((u) => ({ u, el: $(`[data-node="${CSS.escape(u.node.id)}"]`, dg) }))
      .filter((w) => w.el)
      .map((w) => ({ ...w, ...route(w.el, to, 0.7, 16) }))
      .sort((p, q) => p.x - q.x);
    ways.forEach((w, i) => {
      const d = path(w, at(rel, "top", (i + 1) / (ways.length + 1)));
      out.push(`<path class="wire relay${w.u.node.online ? "" : " off"}${animate ? " fade" : ""}" d="${d}"/>`);
    });
  });
  svgEl.innerHTML = out.join("");
}

async function pageMachines(view) {
  let last = "";
  let release;
  let first = true;
  let observer;
  call("GET", "/api/admin/update").then((result) => { release = result; }).catch(() => {});
  const draw = async () => {
    const { nodes } = await call("GET", "/api/admin/nodes");
    for (const n of nodes) {
      if (release && Object.hasOwn(release.older, n.id) && release.older[n.id] === n.version) n.update = release.version;
    }
    const sig = JSON.stringify(nodes.map((n) => (n.online ? { ...n, last_seen: 0 } : { ...n, ago: fmtAgo(n.last_seen) })));
    if (sig === last || !view.isConnected) return;
    last = sig;
    const host = nodes.find((n) => n.id === D.control_node);
    const members = nodes.filter((n) => n !== host);
    const relays = relaysOf(nodes);
    view.innerHTML = `
      <section class="section card">
        ${head("network", i18n("ui.devices"), `<button type="button" class="btn primary small" id="add-node">${svg("plus")}${i18n("ui.add-device")}</button>`)}
        <div class="diagram${first ? "" : " calm"}" role="group" aria-label="${i18n("ui.device-diagram")}">
          <svg class="wires" aria-hidden="true"></svg>
          <div class="lane">
            <span class="lane-label">${i18n("ui.device.control")}</span>
            <div class="lane-boxes">${host ? nodeBox(host) : ""}</div>
          </div>
          <div class="lane">
            <span class="lane-label">${i18n("ui.device.member")}</span>
            <div class="lane-boxes">${members.length ? members.map(nodeBox).join("") : `<button type="button" class="mbox ghost" id="ghost-add">${svg("plus")}<span>${i18n("ui.add-the-first-device")}</span></button>`}</div>
          </div>
          ${relays.length ? `
          <div class="lane">
            <span class="lane-label">${i18n("ui.relay")}</span>
            <div class="lane-boxes">${relays.map(relayBox).join("")}</div>
          </div>` : ""}
        </div>
        <ul class="legend" aria-label="${i18n("ui.legend")}">
          <li><svg viewBox="0 0 34 10" aria-hidden="true"><path class="wire" d="M2 5c10-3 20 3 30 0"/></svg>${i18n("ui.accounts-and-permissions-sync")}</li>
          ${relays.length ? `<li><svg viewBox="0 0 34 10" aria-hidden="true"><path class="wire relay" d="M2 5c10-3 20 3 30 0"/></svg>${i18n("ui.via-relay")}</li>` : ""}
          ${Object.entries(ROUTE_ICON).filter(([k]) => nodes.some((n) => n.addrs.some((a) => a.kind === k))).map(([k, ic]) => `<li><span class="rchip">${svg(ic)}</span>${esc(P.label(k))}</li>`).join("")}
        </ul>
      </section>`;
    $("#add-node").onclick = joinSheet;
    const ghost = $("#ghost-add", view);
    if (ghost) ghost.onclick = joinSheet;
    $$("[data-node]", view).forEach((b) => (b.onclick = () => nodeSheet(nodes.find((n) => n.id === b.dataset.node))));
    $$("[data-relay]", view).forEach((b) => (b.onclick = () => relaySheet(relays[+b.dataset.relay])));
    const dg = $(".diagram", view);
    wires(dg, nodes, relays, first);
    observer?.disconnect();
    let size = `${dg.clientWidth}x${dg.clientHeight}`;
    observer = new ResizeObserver(() => {
      const now = `${dg.clientWidth}x${dg.clientHeight}`;
      if (now === size) return;
      size = now;
      wires(dg, nodes, relays, false);
    });
    observer.observe(dg);
    first = false;
  };
  await draw();
  if (!view.isConnected) return;
  let polling = false;
  const t = setInterval(async () => {
    if (polling || sheetClose) return;
    polling = true;
    try { await draw(); } catch {} finally { polling = false; }
  }, 2500);
  stopTimers.push(() => {
    clearInterval(t);
    observer?.disconnect();
  });
}

function nodeSheet(n) {
  const host = n.id === D.control_node;
  const addrs = n.addrs.filter((a) => !isLoopback(a.url));
  const sheet = openSheet(`
    <div class="sheet-head">
      <span class="ico${host ? " yellow" : ""}">${svg("monitor")}</span>
      <div class="sheet-title"><div class="name">${esc(n.name)}</div><div class="meta">${host ? i18n("ui.control-device") : i18n("ui.member-device")}${n.self ? ` · ${i18n("ui.connected")}` : ""}</div></div>
    </div>
    <dl class="facts">
      <div><dt>${i18n("ui.status")}</dt><dd data-status><span class="dot${n.online ? " on" : ""}"></span> ${n.online ? i18n("ui.online") : i18n("ui.offline-last-seen") + esc(fmtAgo(n.last_seen))}</dd></div>
      <div><dt>${i18n("ui.version")}</dt><dd>${esc(n.version || i18n("ui.unknown"))}</dd></div>
      <div><dt>${i18n("manage.nodes.joined")}</dt><dd>${esc(fmtAgo(n.joined))}</dd></div>
    </dl>
    ${n.update ? `
      <p class="kv">${esc(i18n("manage.nodes.updateVersion", { version: n.update }))}</p>
      ${copyBox("syncem update", i18n("manage.nodes.updateCommand"))}
      <p class="hint">${esc(i18n("manage.nodes.updateHint", { name: n.name }))}</p>` : ""}
    ${copyRow(i18n("ui.device-id"), n.id)}
    ${host ? "" : `<form data-relay-name>
      <label class="f"><span>${i18n("manage.relay.claimedDomain")}</span><input name="relay_name" value="${esc(n.relay_name || "")}" placeholder="${i18n("ui.not-enabled")}" autocomplete="off" autocapitalize="off" spellcheck="false" required></label>
      <button type="submit" class="btn small" disabled>${i18n("manage.relay.saveName")}</button>
    </form>`}
    <p class="kv">${i18n("ui.address")}</p>
    ${addrs.length ? `<div class="tiles live">${addrs.map((a) => `
      <button type="button" class="tile" data-addr="${n.addrs.indexOf(a)}" data-copy="${esc(a.url)}" aria-label="${esc(i18n("paths.copyAddress", { url: a.url }))}" title="${i18n("ui.copy")}">
        <span class="ico small">${svg(ROUTE_ICON[a.kind] || "pin")}</span>
        <span class="tile-t url">${esc(hostPort(a.url))}</span>
        <span class="tile-s" aria-live="polite"></span>
      </button>`).join("")}</div>
      <p class="hint unreached" data-unreached hidden>${i18n("paths.noReachableHint")}</p>` : `<p class="empty-line">${i18n("ui.no-addresses-are-available-beyond-this-device")}</p>`}
    <div class="sheet-buttons">
      <button type="button" class="btn" data-access>${svg("globe")}${i18n("ui.access")}</button>
      ${n.self ? `<button type="button" class="btn" data-cancel>${i18n("ui.done")}</button>` : `<button type="button" class="btn" data-files>${svg("folder")}${i18n("manage.nodes.openFiles")}</button>`}
    </div>
    ${host ? "" : `<button type="button" class="link-btn danger sheet-danger" data-remove>${svg("trash")}${i18n("ui.remove-from-system")}</button>`}`, { wide: true, onClose: () => checks.stop() });
  const show = (states) => {
    const fast = P.fastest(states);
    states.forEach((st, i) => {
      const a = n.addrs[i], line = $(`[data-addr="${i}"] .tile-s`, sheet);
      if (line) line.innerHTML = `<span class="node-dot ${{ ok: "on", checking: "wait", wrong: "warn" }[st.status] || ""}"></span>` +
        esc(`${P.label(a.kind)}${a.via ? " · " + shortVia(a.via) : ""} · ${P.says(st, st === fast)}`);
    });
    // Online for the control, yet nothing answers here: say so instead of "Online".
    if (!n.online || n.self || fast || states.some((st) => st.status === "checking")) return;
    $("[data-status]", sheet).innerHTML = `<span class="node-dot warn"></span> ${i18n("paths.noReachable")}`;
    const hint = $("[data-unreached]", sheet);
    if (hint) hint.hidden = false;
  };
  const checks = P.watch(n.addrs, n.id, show);
  show(checks.states);
  const relayNameForm = $("[data-relay-name]", sheet);
  if (relayNameForm) {
    const field = relayNameForm.elements.relay_name;
    const button = $("button", relayNameForm);
    const sync = () => (button.disabled = !field.value.trim() || field.value.trim() === (n.relay_name || ""));
    relayNameForm.oninput = sync;
    relayNameForm.onsubmit = async (e) => {
      e.preventDefault();
      field.readOnly = true;
      await busy(button, async () => {
        const result = await call("PUT", `/api/admin/nodes/${encodeURIComponent(n.id)}/relay-name`, { relay_name: field.value.trim() });
        n.relay_name = field.value = result.relay_name;
        toast(i18n("ui.saved"));
      });
      field.readOnly = false;
      sync();
    };
  }
  $("[data-access]", sheet).onclick = () => (n.self ? (closeSheet(), (location.hash = "access")) : openNode(n, "/__syncem/manage#access", checks));
  const files = $("[data-files]", sheet);
  if (files) files.onclick = () => openNode(n, "/", checks);
  const remove = $("[data-remove]", sheet);
  if (remove) remove.onclick = async () => {
    if (!(await confirmSheet({ title: `${i18n("ui.remove")}${n.name}?`, desc: i18n("ui.that-device-will-stop-receiving-accounts-and-permissio"), confirm: i18n("ui.remove.action") }))) return;
    try {
      await call("DELETE", "/api/admin/nodes/" + encodeURIComponent(n.id));
      toast(i18n("ui.removed"));
      render();
    } catch (err) {
      toast(err.message, true);
    }
  };
}

function relaySheet(r) {
  openSheet(`
    <div class="sheet-head">
      <span class="ico">${svg("server")}</span>
      <div class="sheet-title"><div class="name">${i18n("ui.relay")} ${esc(r.via ? shortVia(r.via) : "")}</div><div class="meta">${i18n("ui.tls-forwarding-no-decryption")}</div></div>
    </div>
    ${r.via ? copyRow(i18n("ui.relay-address"), r.via) : `<p class="hint">${i18n("ui.this-older-device-has-not-reported-a-relay-address")}</p>`}
    <p class="kv">${i18n("ui.devices-using-this-relay")}</p>
    ${r.users.map((u) => copyRow(`${u.node.name} · ${u.node.online ? i18n("ui.online.status") : i18n("ui.offline")}`, u.url)).join("")}
    <p class="hint">${i18n("ui.dns-for-these-domains-must-point-to-this-relay")}</p>
    <div class="sheet-buttons"><button type="button" class="btn" data-cancel>${i18n("ui.done")}</button></div>`, { wide: true });
}

const sketchBox = (x, y, w, h) =>
  `M${x} ${y + 1}C${x + w * .35} ${y - 1.5} ${x + w * .7} ${y + 1.5} ${x + w} ${y}` +
  `C${x + w + 1.5} ${y + h * .4} ${x + w - 1} ${y + h * .7} ${x + w + .5} ${y + h}` +
  `C${x + w * .65} ${y + h + 1.5} ${x + w * .3} ${y + h - 1.5} ${x - .5} ${y + h + .5}` +
  `C${x - 1.5} ${y + h * .6} ${x + 1} ${y + h * .3} ${x} ${y + 1}z`;
const artIcon = (name, x, y, size) => `<g class="relay-art-icon" transform="translate(${x} ${y}) scale(${size / 24})">${ICON[name]}</g>`;
const clip = (t, n) => (t.length > n ? t.slice(0, n - 1) + "…" : t);

function relayArt(name, host, layout) {
  const T = (k) => esc(i18n(`manage.relay.art.${k}`));
  const dev = esc(clip(name, 14));
  const dom = esc(clip(host, 19));
  if (layout === "wide") {
    return `<svg class="relay-art wide" viewBox="0 0 700 236" aria-hidden="true">
      <path class="relay-art-enc" d="M80 70V30C260 28 440 32 625 30V78"/>
      ${artIcon("lock", 236, 17, 26)}
      <text class="relay-art-enc-label halo" x="268" y="36">${T("encrypted")}</text>
      ${artIcon("phone", 28, 82, 50)}${artIcon("monitor", 70, 78, 62)}
      <text class="halo" x="80" y="168" text-anchor="middle">${T("devices")}</text>
      <path class="relay-art-https" d="M152 121c34-1 68 1 100 0M243 113l10 8-10 8"/>
      <text class="relay-art-small halo" x="202" y="110" text-anchor="middle">HTTPS</text>
      <path class="relay-art-relay" d="${sketchBox(265, 62, 172, 150)}"/>
      ${artIcon("server", 277, 76, 36)}
      <text class="relay-art-strong" x="322" y="92">${esc(i18n("manage.relay.art.vps"))}</text>
      <text class="relay-art-small" x="322" y="113">${T("port")}</text>
      <path class="relay-art-rule" d="M279 131c48-1 96 1 144 0"/>
      <text class="relay-art-small" x="351" y="157" text-anchor="middle">${T("seesDomain")}</text>
      <text class="relay-art-mono" x="351" y="182" text-anchor="middle">${dom}</text>
      <path class="relay-art-tunnel" d="M553 114c-34 1-68-1-104 0M553 132c-34-1-68 1-104 0M459 110l-12 13 12 13"/>
      <text class="relay-art-small halo" x="500" y="160" text-anchor="middle">${T("tunnel")}</text>
      <path class="relay-art-host" d="${sketchBox(560, 78, 130, 92)}"/>
      ${artIcon("monitor", 604, 86, 42)}
      <text class="relay-art-device" x="625" y="153" text-anchor="middle">${dev}</text>
      <path class="relay-art-flow" d="M152 121c34-1 68 1 100 0M437 123c40 0 80 0 116 0"/>
    </svg>`;
  }
  return `<svg class="relay-art tall" viewBox="0 0 340 472" aria-hidden="true">
    <path class="relay-art-enc" d="M206 52H300C298 200 302 300 300 430H232"/>
    ${artIcon("lock", 287, 196, 26)}
    <text class="relay-art-enc-label halo" transform="translate(326 228) rotate(90)">${T("encrypted")}</text>
    ${artIcon("phone", 52, 18, 50)}${artIcon("monitor", 96, 12, 62)}
    <text class="halo" x="120" y="100" text-anchor="middle">${T("devices")}</text>
    <path class="relay-art-https" d="M120 112c1 18-1 36 0 52M112 155l8 10 8-10"/>
    <text class="relay-art-small halo" x="134" y="144">HTTPS</text>
    <path class="relay-art-relay" d="${sketchBox(20, 172, 220, 136)}"/>
    ${artIcon("server", 34, 184, 36)}
    <text class="relay-art-strong" x="80" y="200">${esc(i18n("manage.relay.art.vps"))}</text>
    <text class="relay-art-small" x="80" y="221">${T("port")}</text>
    <path class="relay-art-rule" d="M34 238c64-1 128 1 192 0"/>
    <text class="relay-art-small" x="130" y="262" text-anchor="middle">${T("seesDomain")}</text>
    <text class="relay-art-mono" x="130" y="287" text-anchor="middle">${dom}</text>
    <path class="relay-art-tunnel" d="M121 386c1-22-1-44 0-66M139 386c-1-22 1-44 0-66M118 330l12-14 12 14"/>
    <text class="relay-art-small halo" x="152" y="358">${T("tunnel")}</text>
    <path class="relay-art-host" d="${sketchBox(40, 392, 180, 74)}"/>
    ${artIcon("monitor", 56, 408, 42)}
    <text class="relay-art-device" x="104" y="436">${dev}</text>
    <path class="relay-art-flow" d="M120 112c1 18-1 36 0 52M130 308c0 26 0 52 0 84"/>
  </svg>`;
}

function relayInfoSheet(s, opener) {
  const name = { name: esc(s.name) };
  const domain = s.relay_host || s.relay_target || "";
  const host = domain || "pc.example.com";
  const sheet = openSheet(`
    <div class="sheet-head">
      <span class="ico">${svg("info")}</span>
      <div class="sheet-title"><div class="name" id="relay-info-title" tabindex="-1">${i18n("manage.relay.info.title")}</div><div class="meta">${i18n("manage.relay.info.meta", name)}</div></div>
    </div>
    <div class="relay-info">
      <p>${i18n("manage.relay.info.what", name)}</p>
      <figure class="relay-figure" role="img" aria-label="${esc(i18n("manage.relay.info.figure", { name: s.name }))}">
        ${relayArt(s.name, host, "wide")}
        ${relayArt(s.name, host, "tall")}
      </figure>
      <h4>${i18n("manage.relay.info.whenTitle")}</h4>
      <p>${i18n("manage.relay.info.need", name)}</p>
      <h4>${i18n("manage.relay.info.needTitle")}</h4>
      <ul class="relay-needs">
        <li>${svg("server")}<span>${i18n("manage.relay.info.vps")}</span></li>
        <li>${svg("link")}<span>${i18n("manage.relay.info.dns")}</span></li>
      </ul>
      <h4>${i18n("manage.relay.info.stepsTitle")}</h4>
      <ol class="relay-steps">
        <li><div>${i18n("manage.relay.info.step1")}${accessField(i18n("ui.domain-pointing-to-the-vps"), "install_domain", domain, 'placeholder="pc.example.com"')}${RelayInstall.box(domain)}</div></li>
        <li><span>${i18n("manage.relay.info.step2")}</span></li>
        <li><span>${i18n("manage.relay.info.step3")}</span></li>
      </ol>
      <h4>${i18n("manage.relay.info.privateTitle")}</h4>
      <p class="relay-private">${svg("lock")}<span>${i18n("manage.relay.info.private", name)}</span></p>
    </div>
    <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>${i18n("ui.done")}</button></div>`, {
    wide: true,
    onClose: () => {
      sheet.removeAttribute("aria-labelledby");
      opener.focus();
    },
  });
  RelayInstall.bind(sheet, $('[name="install_domain"]', sheet));
  sheet.setAttribute("aria-labelledby", "relay-info-title");
  $("#relay-info-title", sheet).focus({ preventScroll: true });
}

// openNode moves to a node through the fastest address that has answered,
// or the first one to answer.
async function openNode(n, next, checks = P.watch(n.addrs, n.id)) {
  let b = P.fastest(checks.states);
  if (!b) {
    toast(i18n("ui.finding-the-fastest-route"));
    b = await checks.first;
  }
  if (!b) return toast(`${i18n("ui.can-t-reach")}${n.name}${i18n("ui.from-this-device")}`, true);
  P.handoff(b.url, next);
}

function joinSheet() {
  const addrs = D.addrs || [];
  const sheet = openSheet(`
    <h3>${i18n("ui.add-device")}</h3>
    <p class="desc">${i18n("ui.the-new-device-connects-to-the-control-device-at-these", { name: esc(D.node_name) })}</p>
    <form>
      ${addrs.map((a) => `<label class="tick"><input type="checkbox" name="url" value="${esc(a.url)}"${isLoopback(a.url) ? "" : " checked"}> ${esc(P.label(a.kind))}: ${esc(a.url)}</label>`).join("")}
      ${!addrs.some((a) => a.kind === "relay") ? `<p class="hint">${i18n("ui.no-tailscale-devices-can-connect-through-a-relay")} <a class="link-btn" href="#access-relay">${i18n("ui.set-up-a-relay")}</a></p>` : ""}
      <label class="f"><span>${i18n("ui.other-address-if-any", { name: esc(D.node_name) })}</span><input name="other" placeholder="http://192.168.1.10:7460" autocomplete="off" autocapitalize="off" spellcheck="false"><span class="hint">${i18n("ui.address-hint-same-network-not-new-device")}</span></label>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.cancel.dismiss")}</button>
        <button type="submit" class="btn primary">${i18n("ui.create-code")}</button>
      </div>
    </form>`, { wide: true });
  const f = $("form", sheet);
  $("a[href='#access-relay']", sheet)?.addEventListener("click", closeSheet);
  f.onsubmit = (e) => {
    e.preventDefault();
    const urls = $$("input[name=url]:checked", f).map((i) => i.value);
    if (f.other.value.trim()) urls.push(f.other.value.trim());
    if (!urls.length) return toast(i18n("ui.select-at-least-one-address"), true);
    busy($("button[type=submit]", f), async () => {
      const res = await call("POST", "/api/admin/join-codes", { urls });
      openSheet(`
        <h3>${i18n("ui.join-code")}</h3>
        ${copyRow(i18n("join.link"), res.url)}
        ${copyRow(i18n("ui.joinCode.label"), res.code)}
        <p class="hint">${i18n("ui.one-time-code")}${esc(fmtLeft(res.expires))}.</p>
        <ol class="steps">
          <li>${i18n("ui.install-on-new-device-with-join-code")}</li>
        </ol>
        ${copyBox(res.install_command, i18n("ui.install-command"))}
        <ol class="steps" start="2">
          <li>${i18n("ui.if-syncem-is-already-installed-open-its-page-on-the-ne")}</li>
          <li>${i18n("ui.the-new-device-will-appear-here-in-a-few-seconds-then")}</li>
        </ol>
        <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>${i18n("ui.done")}</button></div>`, { wide: true, onClose: render });
    });
  };
}

/* ---------- access ---------- */

const httpsPort = (url) => { try { return new URL(url).port || "443"; } catch { return "443"; } };
const onCmd = (p, port) => `tailscale funnel --bg ${p === "443" ? "" : `--https=${p} `}${port}`;
const offCmd = (url, port) => {
  const p = httpsPort(url);
  return `tailscale funnel --https=${p} off && tailscale serve --bg ${p === "443" ? "" : `--https=${p} `}${port}`;
};
const tsBadge = (a) => !a.tailscale ? `<span class="badge">${i18n("ui.not-enabled")}</span>`
  : a.funnel ? `<span class="badge ok">${i18n("ui.public-via-funnel")}</span>` : `<span class="badge ok">${i18n("ui.tailnet-only")}</span>`;

function tailscaleBody(a, name) {
  const port = a.port || "7460";
  if (!a.tailscale) {
    return `
      <p class="lead">${i18n("ui.if")}${esc(name)}${i18n("ui.has-tailscale-run-this-command-to-let-devices-on-the-s")}</p>
      ${copyBox(`tailscale serve --bg ${port}`, i18n("ui.enable-tailscale-serve-command"))}`;
  }
  if (a.funnel) {
    return `
      <p class="lead">${i18n("ui.anyone-with-the-address")}<code>${esc(a.tailscale)}</code>${i18n("ui.can-access-it-without-installing-tailscale")}</p>
      <div class="warn-note">${i18n("ui.the-sign-in-page-is-public-on-the-internet-use-strong")}</div>
      <h3>${i18n("ui.turn-off-funnel-at-this-address")}</h3>
      ${a.foreground ? `<p class="hint">${i18n("ui.this-funnel-runs-from-an-active")}<code>${i18n("ui.tailscale-serve-or-tailscale-funnel")}</code>${i18n("ui.command-in-a-terminal-stop-that-command-ctrl-c-to-turn")}</p>` : copyBox(offCmd(a.tailscale, port), i18n("ui.turn-off-funnel-command"))}`;
  }
  return `
    <p class="lead">${i18n("ui.devices-on-this-tailnet-can-connect-through")}<code>${esc(a.tailscale)}</code>.</p>
    <h3>${i18n("ui.open-to-the-internet-with-funnel")}</h3>
    <p class="hint">${i18n("ui.people-without-tailscale-can-connect-the-funnel-server")}${esc(name)}${i18n("ui.decrypts-it-and-forwards-it-to-syncem")}</p>
    ${!a.funnel_port ? `<div class="warn-note">${i18n("ui.funnel-only-supports-ports-443-8443-or-10000-and-all-a")}</div>`
      : `<p class="hint">${i18n("ui.funnel-makes-every-path-on-a-port-public-and-only-supp")}<code>tailscale serve status</code>${i18n("ui.that-port")}${esc(a.funnel_port)}${i18n("ui.is-unused-or-serves-only-syncem")}</p>
    ${copyBox(onCmd(a.funnel_port, port), i18n("ui.enable-funnel-command"))}`}
    <p class="hint">${i18n("ui.the-first-run-may-print-a-link-to-enable-funnel-in-the")}</p>`;
}

const addrRows = (addrs) => addrs.length ? addrs.map((x) => `
  <li class="item">
    <span class="ico small">${svg(ROUTE_ICON[x.kind] || "pin")}</span>
    <div class="item-main">
      <div class="item-sub">${esc(P.label(x.kind))} <span class="res" data-res="${esc(x.url)}"></span></div>
      <div class="item-title url">${esc(x.url)}</div>
    </div>
    <button type="button" class="icon-btn" data-copy="${esc(x.url)}" aria-label="${i18n("ui.copy")} ${esc(x.url)}" title="${i18n("ui.copy")}">${svg("copy")}</button>
  </li>`).join("") : `<li class="empty-line">${i18n("ui.no-addresses-are-available-beyond-loopback")}</li>`;

async function pageAccess(view) {
  let a = await call("GET", "/api/node/access");
  if (!view.isConnected) return;
  const name = esc(a.settings.name);
  view.innerHTML = `
    <section class="section card">
      ${head("globe", `<span data-access-name>${i18n("ui.access.heading")}${name}</span>`)}
      <p class="lead">${i18n("ui.ways-for-other-devices-to-reach")}<span data-device-name>${name}</span>${i18n("ui.the-browser-measures-each-address-and-switches-to-a-cl")}</p>
      <form id="access-name">
        <label class="f"><span>${i18n("ui.device-name")}</span><input name="name" value="${name}" required autocomplete="off"></label>
        <div class="actions" hidden><p class="warn-note" hidden>${i18n("ui.settings-changed-elsewhere-reload-to-get-the-latest-ve")} <button type="button" class="link-btn" data-reload-name>${i18n("ui.reload")}</button></p><button type="submit" class="btn small primary">${i18n("ui.save-changes")}</button></div>
      </form>
    </section>

    ${fold({ id: "access-addrs", icon: "pulse", tint: "green", title: `${i18n("ui.addresses-for")}${a.settings.name}`, meta: `<span id="addr-count">${count(a.addrs.length)}</span>`, open: true, body: `
      <p class="hint">${i18n("ui.test-each-address-over-the-network-including-through-r")}</p>
      <ul class="items" id="addrs">${addrRows(a.addrs)}</ul>
      <div class="actions"><button type="button" class="btn small" id="check">${svg("pulse")}${i18n("ui.check")}</button></div>` })}

    ${fold({ id: "access-tailscale", icon: "tailscale", title: "Tailscale", meta: `<span id="ts-badge">${tsBadge(a)}</span>`, open: true, body: `<div id="ts-body">${tailscaleBody(a, a.settings.name)}</div>` })}

    ${fold({ id: "access-advanced", icon: "tune", tint: "yellow", title: i18n("ui.advanced"), meta: `<span id="adv-badge" aria-live="polite"></span>`, body: advancedTiles() })}`;

  const f = $("#access-name", view);
  const field = f.elements.name;
  const nameActions = $(".actions", f);
  const staleNote = $(".warn-note", f);
  const nameSubmit = $("button[type=submit]", f);
  let savedName = a.settings.name;
  let saving = false;
  const syncName = () => {
    const dirty = field.value !== savedName;
    nameActions.hidden = !dirty;
    staleNote.hidden = !dirty || savedName === a.settings.name;
    nameSubmit.hidden = !staleNote.hidden;
  };
  f.oninput = syncName;
  $("[data-reload-name]", f).onclick = () => {
    field.value = savedName = a.settings.name;
    syncName();
  };
  const save = async (base, changes) => {
    if (saving) throw new Error(i18n("manage.access.saveInProgress"));
    saving = true;
    try {
      const next = await call("PATCH", "/api/node/access", { ...changes, revision: base.revision });
      if (view.isConnected) {
        if (changes.name !== undefined) field.value = savedName = next.settings.name;
        paint(next);
        toast(i18n("ui.saved"));
      }
      return next;
    } finally {
      saving = false;
    }
  };
  f.onsubmit = (e) => {
    e.preventDefault();
    if (savedName !== a.settings.name) return;
    busy(nameSubmit, () => save(a, { name: field.value }));
  };
  bindCopy(view);
  $$('[data-advanced]', view).forEach((b) => (b.onclick = () => editAccess(b.dataset.advanced, a, b, save)));
  $("#relay-info", view).onclick = (e) => relayInfoSheet(a.settings, e.currentTarget);
  if (location.hash === "#access-relay") {
    $('[data-fold="access-advanced"]', view).open = true;
    $("#access-relay", view).scrollIntoView({ block: "center" });
  }

  const tailscaleKey = (b) => JSON.stringify([b.tailscale, b.funnel, b.funnel_port, b.foreground, b.settings.name]);
  const paint = (next) => {
    const name = next.settings.name;
    if (field.value === savedName) field.value = savedName = name;
    else if (field.value === name) savedName = name;
    if (name !== a.settings.name) {
      $("[data-access-name]", view).textContent = i18n("ui.access.heading") + name;
      $("[data-device-name]", view).textContent = name;
      $('[data-fold="access-addrs"] .hl', view).textContent = i18n("ui.addresses-for") + name;
    }
    if (tailscaleKey(next) !== tailscaleKey(a)) {
      $("#ts-badge", view).innerHTML = tsBadge(next);
      $("#ts-body", view).innerHTML = tailscaleBody(next, name);
      bindCopy($("#ts-body", view));
    }
    if (JSON.stringify(next.addrs) !== JSON.stringify(a.addrs)) {
      $("#addr-count", view).innerHTML = count(next.addrs.length);
      $("#addrs", view).innerHTML = addrRows(next.addrs);
      bindCopy($("#addrs", view));
    }
    a = next;
    D.addrs = a.addrs;
    D.node_name = name;
    syncName();
    paintAdvanced(view, a);
    paintAccessDot(a.status);
  };
  paint(a);
  let polling = false;
  const poll = setInterval(async () => {
    if (polling || saving) return;
    polling = true;
    const base = a;
    const next = await call("GET", "/api/node/access").catch(() => null);
    polling = false;
    if (next && a === base && !saving && view.isConnected) paint(next);
  }, 2500);
  stopTimers.push(() => clearInterval(poll));
  $("#check", view).onclick = (e) => busy(e.currentTarget, async () => {
    $$("[data-res]", view).forEach((el) => {
      el.className = "res";
      el.innerHTML = '<span class="spin"></span>';
    });
    const { results } = await call("POST", "/api/node/check");
    for (const r of results) {
      const el = $(`[data-res="${CSS.escape(r.url)}"]`, view);
      if (!el) continue;
      el.className = "res " + (r.ok ? "ok" : "bad");
      el.textContent = r.ok ? `✓ ${r.ms || "<1"} ms` : `✗ ${r.error}`;
    }
  });
}

/* ---------- public links ---------- */

const LINK_STATE = { expired: "links.state.expired", used_up: "links.state.usedUp", missing: "links.state.missing", forbidden: "links.state.forbidden" };

async function pageLinks(view) {
  const all = D.admin && sessionStorage.getItem("syncem-links-all") === "1";
  const [res, nodes] = await Promise.all([call("GET", "/api/links" + (all ? "?all" : "")), call("GET", "/api/nodes")]);
  const others = nodes.nodes.filter((n) => !n.self);
  const linkItem = (l) => `
    <li class="item${l.state === "active" ? "" : " dim"}">
      <span class="ico small">${svg(l.dir ? "folder" : "link")}</span>
      <div class="item-main">
        <div class="item-title"><span class="link-path">/${esc(l.path === "." ? "" : l.path)}</span>${l.state === "active" ? "" : ` <span class="badge${l.state === "missing" || l.state === "forbidden" ? " warn" : ""}">${i18n(LINK_STATE[l.state])}</span>`}${l.password ? ` <span class="badge">${i18n("links.password")}</span>` : ""}</div>
        <div class="item-sub">${all ? esc(l.user_name) + " · " : ""}${i18n("ui.created")}${esc(fmtAgo(l.created))} · ${l.expires ? esc(fmtLeft(l.expires)) : i18n("links.neverExpires")}</div>
        <div class="item-sub">${l.limit ? i18n("links.downloads.limit", { used: l.used, limit: l.limit }) : i18n("links.downloads.count", { used: l.used })}</div>
      </div>
      <button type="button" class="link-btn danger" data-revoke="${esc(l.id)}">${i18n("ui.revoke")}</button>
    </li>`;
  view.innerHTML = `
    <section class="section card">
      ${head("link", i18n("links.title"), D.admin ? `<label class="tick small"><input type="checkbox" id="links-all"${all ? " checked" : ""}> ${i18n("links.everyone")}</label>` : "")}
      <p class="hint">${i18n("links.hint", { name: D.node_name })}</p>
      ${res.public.length ? "" : `<p class="warn-note">${i18n("links.noPublicAddress")} ${D.admin ? `<a href="#access-relay">${i18n("links.setUpAccess")}</a>` : i18n("links.askAdmin")}</p>`}
      ${res.links.length ? `<ul class="items">${res.links.map(linkItem).join("")}</ul>` : `<p class="empty-line">${i18n("links.empty")}</p>`}
    </section>
    ${others.length ? `<section class="section card">
      ${head("network", i18n("links.otherDevices"))}
      <p class="hint">${i18n("links.otherDevices.hint")}</p>
      <ul class="items">${others.map((n, i) => `
        <li class="item"><div class="item-main"><div class="item-title">${esc(n.name)}</div></div>
          <button type="button" class="btn small" data-node="${i}">${i18n("links.open")}${svg("out")}</button></li>`).join("")}</ul>
    </section>` : ""}`;

  const toggle = $("#links-all", view);
  if (toggle) toggle.onchange = () => {
    sessionStorage.setItem("syncem-links-all", toggle.checked ? "1" : "0");
    render();
  };
  $$("[data-node]", view).forEach((b) => (b.onclick = () => openNode(others[+b.dataset.node], "/__syncem/manage#links")));
  $$("[data-revoke]", view).forEach((b) => (b.onclick = async () => {
    const ok = await confirmSheet({ title: i18n("links.revoke.title"), desc: i18n("links.revoke.desc"), confirm: i18n("ui.revoke") });
    if (ok) busy(b, async () => {
      await call("DELETE", "/api/links/" + encodeURIComponent(b.dataset.revoke));
      render();
    });
  }));
}

const PAGES = { account: pageAccount, links: pageLinks, users: pageUsers, machines: pageMachines, access: pageAccess };

/* ---------- start ---------- */

$("#logout").title = `${i18n("ui.sign-out")} (${D.user})`;
$("#logout").onclick = () => (location.href = "/logout");
$("#foot").textContent = `${D.node_name}${D.control ? ` · ${i18n("ui.device.control")}` : ""} · syncem ${D.version}`;
window.addEventListener("hashchange", render);
render();

function decodeBase64(b64) {
  const bin = atob(b64);
  return new TextDecoder().decode(Uint8Array.from(bin, (c) => c.charCodeAt(0)));
}
