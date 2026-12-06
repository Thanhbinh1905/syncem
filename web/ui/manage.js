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
};
const svg = (name, cls = "") => `<svg viewBox="0 0 24 24"${cls ? ` class="${cls}"` : ""} data-icon="${name}" aria-hidden="true">${ICON[name]}</svg>`;
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

const TABS = [
  { id: "account", label: i18n("ui.213"), icon: "user", control: true },
  { id: "users", label: i18n("ui.154"), icon: "users", admin: true, control: true },
  { id: "machines", label: i18n("ui.128"), icon: "network", admin: true, control: true },
  { id: "access", label: i18n("ui.205"), icon: "globe", admin: true },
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
    throw new Error(i18n("ui.096"));
  }
  if (r.status === 401) {
    location.href = "/login?next=" + encodeURIComponent(location.pathname + location.hash);
    throw new Error(i18n("ui.164"));
  }
  if (r.status === 204) return null;
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(data.error || `${i18n("ui.123")} ${r.status}`);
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
  if (!unix) return i18n("ui.257");
  const s = Math.round(Date.now() / 1000 - unix);
  if (s < 60) return i18n("ui.318");
  if (s < 3600) return `${Math.floor(s / 60)}${i18n("ui.012")}`;
  if (s < 86400) return `${Math.floor(s / 3600)}${i18n("ui.007")}`;
  if (s < 30 * 86400) return `${Math.floor(s / 86400)}${i18n("ui.011")}`;
  return new Date(unix * 1000).toLocaleDateString(document.documentElement.lang === "en" ? "en-US" : "vi-VN");
}

function fmtLeft(unix) {
  const s = unix - Date.now() / 1000;
  if (s <= 0) return i18n("ui.372");
  if (s < 3600) return `${i18n("ui.263")}${Math.max(1, Math.floor(s / 60))}${i18n("ui.extra08")}`;
  if (s < 86400) return `${i18n("ui.263")}${Math.round(s / 3600)}${i18n("ui.extra09")}`;
  return `${i18n("ui.263")}${Math.round(s / 86400)}${i18n("ui.extra10")}`;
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
  toast(i18n("ui.338"));
}

const copyBox = (value, label) => `
  <div class="copy">
    <div class="secret" data-copy-value>${esc(value)}</div>
    <button type="button" class="icon-btn" data-copy="${esc(value)}" aria-label="${i18n("ui.172")} ${esc(label)}" title="${i18n("ui.172")}">${svg("copy")}</button>
  </div>`;

const copyRow = (label, value) => `
  <div class="crow">
    <div class="crow-main"><span class="crow-l">${esc(label)}</span><span class="crow-v">${esc(value)}</span></div>
    <button type="button" class="icon-btn" data-copy="${esc(value)}" aria-label="${i18n("ui.172")} ${esc(label)}" title="${i18n("ui.172")}">${svg("copy")}</button>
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
        <button type="button" class="btn" data-cancel>${i18n("ui.188")}</button>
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

// best measures a node's addresses and returns the fastest that answers as that node.
async function best(addrs, nodeID) {
  const live = await P.measure(addrs.map((a) => (typeof a === "string" ? { url: a, kind: "extra" } : a)), nodeID);
  return live[0];
}

async function goControl(tab) {
  const view = $("#view");
  view.innerHTML = `<section class="section card"><p class="lead"><span class="spin"></span>${i18n("ui.322")}</p></section>`;
  const b = await best(D.control_urls || [], D.control_node);
  if (!b) {
    view.innerHTML = `<section class="section card"><h2>${i18n("ui.105")}</h2>
      <p class="lead">${i18n("ui.215")}</p>
      ${(D.control_urls || []).length ? `<ul class="items">${D.control_urls.map((u) => `<li class="item"><a class="link-btn" href="${esc(u)}/__syncem/manage#${tab}">${esc(u)}</a></li>`).join("")}</ul>` : ""}</section>`;
    return;
  }
  await P.handoff(b.url, "/__syncem/manage#" + tab);
}

/* ---------- tabs ---------- */

function current() {
  const id = location.hash.slice(1);
  const t = TABS.find((x) => x.id === id && allowed(x));
  if (t) return t;
  return TABS.find((x) => allowed(x) && local(x)) || TABS[0];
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
    return `<a class="${cls}" href="#${t.id}" aria-label="${esc(t.label)}${far ? i18n("ui.extra11") : ""}"${far ? ` data-far="${t.id}" title="${i18n("ui.extra12")}${i18n("ui.281")}"` : ""}${t.id === tab.id ? ' aria-current="page"' : ""}>${svg(t.icon)}<span class="tab-l">${esc(t.label)}</span>${far ? svg("out", "far") : ""}</a>`;
  }).join("");
  $$("[data-far]").forEach((a) => (a.onclick = (e) => {
    e.preventDefault();
    goControl(a.dataset.far);
  }));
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
  view.innerHTML = `<section class="section card"><p class="lead"><span class="spin"></span>${i18n("ui.331")}</p></section>`;
  PAGES[tab.id](view).catch((err) => {
    view.innerHTML = `<section class="section card"><h2>${i18n("ui.101")}</h2><p class="lead">${esc(err.message)}</p></section>`;
  });
}

/* ---------- account ---------- */

const kindName = (s) => (s.kind === "browser" ? i18n("ui.207") : s.scope ? i18n("ui.200") : "Token");

async function pageAccount(view) {
  const [mine, nodes] = await Promise.all([call("GET", "/api/me/sessions"), call("GET", "/api/nodes")]);
  const browsers = mine.sessions.filter((s) => s.kind === "browser");
  const tokens = mine.sessions.filter((s) => s.kind !== "browser");
  const nodeName = (id) => nodes.nodes.find((n) => n.id === id)?.name || i18n("ui.282");
  const sessionItem = (s) => `
    <li class="item">
      <div class="item-main">
        <div class="item-title">${esc(s.name || kindName(s))}${s.id === mine.current ? ` <span class="badge ok">${i18n("ui.299")}</span>` : ""}</div>
        <div class="item-sub">${esc(kindName(s))}${s.scope ? ` · ${esc(nodeName(s.scope.node_id))}: /${esc(s.scope.path === "." ? "" : s.scope.path)} (${s.scope.access === "read" ? i18n("ui.262") : i18n("ui.381")})` : ""}</div>
        <div class="item-sub">${i18n("ui.064")}${esc(fmtAgo(s.last_seen || s.created))}${s.last_ip ? " · " + esc(s.last_ip) : ""}${s.expires ? " · " + esc(fmtLeft(s.expires)) : ""}</div>
      </div>
      <button type="button" class="link-btn danger" data-end="${esc(s.id)}">${s.id === mine.current ? i18n("ui.351") : s.kind === "browser" ? i18n("ui.351") : i18n("ui.183")}</button>
    </li>`;
  view.innerHTML = `
    <section class="section card hero">
      <span class="avatar" aria-hidden="true">${esc([...D.user][0] || i18n("ui.024"))}</span>
      <div class="hero-main">
        <h2>${i18n("ui.248")}${esc(D.user)} ${D.admin ? '<span class="badge admin">admin</span>' : ""}</h2>
        <p class="lead">${D.admin ? i18n("ui.030") : i18n("ui.031")}</p>
      </div>
    </section>

    <div class="tiles">
      <button type="button" class="tile" id="pw-open"><span class="ico">${svg("key")}</span><span class="tile-t"><span class="hl">${i18n("ui.363")}</span></span><span class="tile-s">${i18n("ui.144")}</span></button>
      <button type="button" class="tile" id="new-mount"><span class="ico yellow">${svg("drive")}</span><span class="tile-t"><span class="hl">${i18n("ui.075")}</span></span><span class="tile-s">Finder, File Explorer, Files</span></button>
      <button type="button" class="tile" id="new-agent"><span class="ico green">${svg("term")}</span><span class="tile-t"><span class="hl">${i18n("ui.197")}</span></span><span class="tile-s">${i18n("ui.extra15")}</span></button>
    </div>

    ${fold({ id: "acc-theme", icon: "palette", tint: "yellow", title: i18n("theme.title"), open: true,
      body: `<p class="hint">${i18n("theme.hint")}</p><div class="themes" data-themes><p class="lead"><span class="spin"></span>${i18n("ui.331")}</p></div>` })}
    ${fold({ id: "acc-tokens", icon: "term", tint: "green", title: i18n("ui.201"), meta: count(tokens.length),
      body: tokens.length ? `<ul class="items">${tokens.map(sessionItem).join("")}</ul>` : `<p class="empty-line">${i18n("ui.046")}</p>` })}
    ${fold({ id: "acc-devices", icon: "phone", title: i18n("ui.181"), meta: count(browsers.length), open: true,
      body: `<ul class="items">${browsers.map(sessionItem).join("")}</ul>` })}`;

  $("#pw-open").onclick = passwordSheet;
  $$("[data-end]", view).forEach((b) => (b.onclick = async () => {
    const s = mine.sessions.find((x) => x.id === b.dataset.end);
    const self = s.id === mine.current;
    const ok = await confirmSheet({
      title: self ? i18n("ui.352") : s.kind === "browser" ? i18n("ui.extra16") : i18n("ui.extra17"),
      desc: s.kind === "browser" ? i18n("ui.180") : i18n("ui.extra18"),
      confirm: self || s.kind === "browser" ? i18n("ui.351") : i18n("ui.183"),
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
  themesSection($("[data-themes]", view)).catch((err) => {
    $("[data-themes]", view).innerHTML = `<p class="lead">${esc(err.message)}</p>`;
  });
}

/* ---------- theme ---------- */

const previewOf = (t) => ({ id: t.id, name: t.name, css: t.css, color: t.theme_color, scheme: t.color_scheme });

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
          ${!t.builtin && data.can_install ? `<button type="button" class="icon-btn more" data-menu="${i}" aria-label="${esc(t.name)}" title="${esc(t.name)}">${svg("more")}</button>` : ""}
        </li>`).join("")}
      </ul>
      ${data.can_install ? `<div class="actions"><button type="button" class="btn small" data-install>${svg("plus")}${i18n("theme.install")}</button></div>` : ""}`;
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
        <button type="button" class="btn" data-cancel>${i18n("ui.188")}</button>
        <button type="submit" class="btn primary">${i18n("theme.check")}</button>
      </div>
    </form>
    <div data-found></div>`, { wide: true });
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
      <button type="button" class="btn" data-cancel>${i18n("ui.188")}</button>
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
    <h3>${i18n("ui.363")}</h3>
    <p class="desc">${i18n("ui.145")}</p>
    <form>
      <input type="text" name="username" value="${esc(D.user)}" autocomplete="username" hidden>
      <label class="f"><span>${i18n("ui.290")}</span><input type="password" name="old" autocomplete="current-password" required></label>
      <label class="f"><span>${i18n("ui.291")}</span><input type="password" name="new" autocomplete="new-password" minlength="8" required></label>
      <label class="f"><span>${i18n("ui.296")}</span><input type="password" name="confirm" autocomplete="new-password" minlength="8" required></label>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.188")}</button>
        <button type="submit" class="btn primary">${i18n("ui.362")}</button>
      </div>
    </form>`);
  const f = $("form", sheet);
  f.old.focus();
  f.onsubmit = (e) => {
    e.preventDefault();
    if (f.new.value !== f.confirm.value) return toast(i18n("ui.082"), true);
    busy($("button[type=submit]", f), async () => {
      await call("POST", "/api/me/password", { old: f.old.value, new: f.new.value });
      toast(i18n("ui.344"));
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
  const self = nodes.find((n) => n.self) || nodes[0];
  const sheet = openSheet(`
    <h3>${mount ? i18n("ui.075") : i18n("ui.197")}</h3>
    <p class="desc">${mount ? i18n("ui.231") : i18n("ui.027")}</p>
    <form>
      <label class="f"><span>${i18n("ui.310")}</span><input name="name" placeholder="${mount ? i18n("ui.127") : i18n("ui.026")}" autocomplete="off"></label>
      <label class="f"><span>${i18n("ui.278")}</span><select name="node">${nodeOptions(nodes, self?.id)}</select></label>
      <label class="tick"><input type="checkbox" name="limit"> ${i18n("ui.052")}</label>
      <div class="cols" data-limit hidden>
        <label class="f"><span>${i18n("ui.306")}</span><input name="path" placeholder="/Photos" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
        <label class="f"><span>${i18n("ui.302")}</span><select name="access"><option value="write">${i18n("ui.361")}</option><option value="read">${i18n("ui.053")}</option></select></label>
      </div>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.188")}</button>
        <button type="submit" class="btn primary">${i18n("ui.225")}</button>
      </div>
    </form>`);
  const f = $("form", sheet);
  f.limit.onchange = () => ($("[data-limit]", sheet).hidden = !f.limit.checked);
  f.onsubmit = (e) => {
    e.preventDefault();
    busy($("button[type=submit]", f), async () => {
      const body = { name: f.name.value.trim(), kind };
      if (f.limit.checked) body.scope = { node_id: f.node.value, path: f.path.value.trim() || "/", access: f.access.value };
      const res = await call("POST", "/api/me/tokens", body);
      const node = nodes.find((n) => n.id === f.node.value);
      showToken(kind, res, node);
    });
  };
}

function showToken(kind, res, node) {
  const addrs = (node?.addrs || []).filter((a) => !isLoopback(a.url));
  const secure = addrs.filter((a) => a.url.startsWith("https://"));
  const list = (secure.length ? secure : addrs.length ? addrs : node?.addrs || []);
  if (kind === "mount") {
    const sheet = openSheet(`
      <h3>${i18n("manage.drive")} ${i18n("ui.extra63")}${esc(node?.name || i18n("ui.extra19"))}</h3>
      <div class="warn-note">${i18n("ui.199")}</div>
      <p class="kv">${i18n("ui.377")}</p>
      ${list.length > 1 ? `<label class="f"><select name="addr">${list.map((a) => `<option value="${esc(a.url)}">${esc(P.label(a.kind))}: ${esc(a.url)}</option>`).join("")}</select></label>` : ""}
      <div data-url>${copyBox((list[0]?.url || location.origin) + "/dav/", i18n("ui.377"))}</div>
      <p class="kv">${i18n("ui.313")}</p>${copyBox(res.user, i18n("ui.313"))}
      <p class="kv">${i18n("ui.288")}</p>${copyBox(res.token, "token")}
      <ul class="steps">
        <li><b>macOS:</b> ${i18n("ui.extra65")}${i18n("ui.377")}.</li>
        <li><b>Windows:</b> ${i18n("ui.extra67")}${i18n("ui.377")}.</li>
        <li>${i18n("ui.extra68")}${i18n("ui.377")}${i18n("ui.extra69")}</li>
        <li>${i18n("ui.extra70")}</li>
      </ul>
      <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>${i18n("ui.249")}</button></div>`, { wide: true, onClose: render });
    const sel = $("select[name=addr]", sheet);
    if (sel) sel.onchange = () => {
      $("[data-url]", sheet).innerHTML = copyBox(sel.value + "/dav/", i18n("ui.377"));
      bindCopy(sheet);
    };
    return;
  }
  const server = list[0]?.url || location.origin;
  openSheet(`
    <h3>${i18n("ui.197")}</h3>
    <div class="warn-note">${i18n("ui.198")}</div>
    ${copyBox(res.token, "token")}
    <p class="kv">${i18n("ui.extra20")}</p>
    ${copyBox(`export SYNCEM_SERVER=${shq(server)}\nexport SYNCEM_TOKEN=${shq(res.token)}`, i18n("ui.extra21"))}
    <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>${i18n("ui.249")}</button></div>`, { wide: true, onClose: render });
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
      <label class="f g-node"><span>${i18n("ui.278")}</span><select name="node">${nodeOptions(nodes, g.node_id)}</select></label>
      <label class="f g-path"><span>${i18n("ui.306")}</span><input name="path" value="${esc(g.path && g.path !== "." ? "/" + g.path : "/")}" placeholder="/${i18n("ui.extra22")}" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
      <label class="f g-access"><span>${i18n("ui.302")}</span><select name="access"><option value="read"${g.access === "read" ? " selected" : ""}>${i18n("ui.extra23")}</option><option value="write"${g.access !== "read" ? " selected" : ""}>${i18n("ui.extra24")}</option></select></label>
      <label class="f g-quota"><span>${i18n("ui.270")}</span><span class="quota"><input name="quota" type="number" min="0" step="any" inputmode="decimal" value="${esc(qv)}" placeholder="∞" title="${i18n("ui.extra25")}${i18n("ui.270")}"><select name="unit" aria-label="${i18n("ui.extra26")}">${Object.keys(UNITS).map((u) => `<option${u === qu ? " selected" : ""}>${u}</option>`).join("")}</select></span></label>
      <button type="button" class="icon-btn" data-drop aria-label="${i18n("ui.035")}" title="${i18n("ui.035")}">${svg("close")}</button>
    </div>`;
}

function grantsEditor(box, grants, nodes) {
  box.innerHTML = `<div class="grants"></div><button type="button" class="link-btn" data-add>${i18n("ui.019")}</button>`;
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
    };
  });
}

function grantText(g, nodes) {
  const n = nodes.find((x) => x.id === g.node_id);
  return `${n ? n.name : i18n("ui.282")}: /${g.path === "." ? "" : g.path} (${g.access === "read" ? i18n("ui.380") : i18n("ui.269")}${g.quota ? `, ${i18n("ui.extra27")}` + fmtSize(g.quota) : ""})`;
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
    ${bases.length > 1 ? `<label class="f"><span>${i18n("ui.295")}</span><select name="base">${bases.map((b) => `<option value="${esc(b.url)}">${esc(b.kind === "current" ? i18n("ui.360") : P.label(b.kind))}: ${esc(b.url)}</option>`).join("")}</select></label>` : ""}
    <div data-link>${copyBox(link(bases[0].url), i18n("ui.375"))}</div>
    <p class="hint" data-reach></p>
    <div class="sheet-buttons">
      ${navigator.share ? `<button type="button" class="btn" data-share>${svg("share")}${i18n("ui.078")}</button>` : ""}
      <button type="button" class="btn primary" data-cancel>${i18n("ui.249")}</button>
    </div>`, { wide: true, onClose: render });
  const sel = $("select[name=base]", sheet);
  const reach = (url) => {
    const kind = bases.find((b) => b.url === url)?.kind;
    $("[data-reach]", sheet).textContent = i18n("ui.068") + (
      kind === "tailscale" ? i18n("ui.157")
        : kind === "extra" || kind === "current" ? i18n("ui.158")
          : i18n("ui.156"));
  };
  reach(bases[0].url);
  if (sel) sel.onchange = () => {
    $("[data-link]", sheet).innerHTML = copyBox(link(sel.value), i18n("ui.375"));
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
        <div class="item-title">${esc(u.name)}${u.id === D.user_id ? ` <span class="badge me">${i18n("ui.256")}</span>` : ""}${u.role === "admin" ? ' <span class="badge admin">admin</span>' : ""}${u.locked ? ` <span class="badge warn">${i18n("ui.373")}</span>` : ""}</div>
        ${u.role === "admin" ? `<div class="item-sub">${i18n("ui.143")}</div>` : u.grants.length ? u.grants.map((g) => `<div class="item-sub">${esc(grantText(g, N))}</div>`).join("") : `<div class="item-sub">${i18n("ui.051")}</div>`}
      </div>
      <button type="button" class="icon-btn" data-user="${esc(u.id)}" aria-label="${i18n("ui.212")}${esc(u.name)}">${svg("more")}</button>
    </li>`;
  view.innerHTML = `
    <section class="section card">
      ${head("users", i18n("ui.154"), `<button type="button" class="btn primary small" id="invite">${svg("plus")}${i18n("ui.148")}</button>`)}
      <ul class="items">${users.users.map(userItem).join("")}</ul>
    </section>
    ${fold({ id: "users-invites", icon: "mail", tint: "yellow", title: i18n("ui.126"), meta: count(invites.invites.length), open: invites.invites.length > 0,
      body: invites.invites.length ? `<ul class="items">${invites.invites.map((i) => `
        <li class="item">
          <div class="item-main">
            <div class="item-title">${esc(i.name)}${i.user_id ? ` <span class="badge">${i18n("ui.376")}</span>` : i.role === "admin" ? ' <span class="badge admin">admin</span>' : ""}</div>
            <div class="item-sub">${i18n("ui.226")}${esc(fmtAgo(i.created))} · ${esc(fmtLeft(i.expires))}</div>
          </div>
          <button type="button" class="link-btn danger" data-uninvite="${esc(i.id)}">${i18n("ui.086")}</button>
        </li>`).join("")}</ul>` : `<p class="empty-line">${i18n("ui.094")}</p>` })}
    ${fold({ id: "users-sessions", icon: "clock", title: i18n("ui.146"), meta: count(sessions.sessions.length),
      body: `<ul class="items">${sessions.sessions.map((s) => `
        <li class="item">
          <div class="item-main">
            <div class="item-title">${esc(s.user_name)} · ${esc(s.name || kindName(s))}</div>
            <div class="item-sub">${esc(kindName(s))} ·${i18n("ui.extra34")}${esc(fmtAgo(s.last_seen || s.created))}${s.last_ip ? " · " + esc(s.last_ip) : ""}</div>
          </div>
          <button type="button" class="link-btn danger" data-kill="${esc(s.id)}">${i18n("ui.114")}</button>
        </li>`).join("")}</ul>` })}`;

  $("#invite").onclick = () => inviteSheet(N);
  $$("[data-user]", view).forEach((b) => (b.onclick = () => userMenu(users.users.find((u) => u.id === b.dataset.user), N)));
  $$("[data-uninvite]", view).forEach((b) => (b.onclick = () => busy(b, async () => {
    await call("DELETE", "/api/admin/invites/" + encodeURIComponent(b.dataset.uninvite));
    render();
  })));
  $$("[data-kill]", view).forEach((b) => (b.onclick = async () => {
    const s = sessions.sessions.find((x) => x.id === b.dataset.kill);
    const ok = await confirmSheet({ title: `${i18n("ui.114")}${i18n("ui.extra64")}${s.user_name}?`, desc: i18n("ui.extra35"), confirm: i18n("ui.114") });
    if (ok) busy(b, async () => {
      await call("DELETE", "/api/admin/sessions/" + encodeURIComponent(s.id));
      render();
    });
  }));
}

function inviteSheet(nodes) {
  const sheet = openSheet(`
    <h3>${i18n("ui.148")}</h3>
    <p class="desc">${i18n("ui.233")}</p>
    <form>
      <div class="cols">
        <label class="f"><span>${i18n("ui.313")}</span><input name="name" required autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="em.yeu" pattern="[a-z0-9._\\-]{1,32}" title="${i18n("ui.057")}"></label>
        <label class="f"><span>${i18n("ui.317")}</span><select name="role"><option value="member">${i18n("ui.184")}</option><option value="admin">${i18n("ui.025")}</option></select></label>
      </div>
      <div data-grants-wrap><p class="kv">${i18n("ui.307")}</p><div data-grants></div></div>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.188")}</button>
        <button type="submit" class="btn primary">${i18n("ui.228")}</button>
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
      showLink(`${i18n("ui.115")}${res.invite.name}`, i18n("ui.080"), res.token);
    });
  };
}

function userMenu(u, nodes) {
  const me = u.id === D.user_id;
  const items = [];
  if (u.role !== "admin") items.push({ label: i18n("ui.176"), run: () => grantsSheet(u, nodes) });
  items.push({ label: i18n("ui.229"), run: async () => {
    try {
      const res = await call("POST", "/api/admin/invites", { user_id: u.id });
      showLink(`${i18n("ui.355")}${u.name}`, i18n("ui.extra36"), res.token);
    } catch (err) {
      toast(err.message, true);
    }
  } });
  if (!me) {
    items.push({ label: u.role === "admin" ? i18n("ui.040") : i18n("ui.039"), run: () => patchUser(u, { role: u.role === "admin" ? "member" : "admin" }, u.role === "admin" ? i18n("ui.extra37") : i18n("ui.extra38")) });
    items.push({ label: u.locked ? i18n("ui.152") : i18n("ui.091"), run: async () => {
      if (!u.locked && !(await confirmSheet({ title: `${i18n("ui.090")}${u.name}?`, desc: i18n("ui.087"), confirm: i18n("ui.extra39") }))) return;
      patchUser(u, { locked: !u.locked }, u.locked ? i18n("ui.337") : i18n("ui.335"));
    } });
    items.push({ label: i18n("ui.251"), danger: true, run: async () => {
      if (!(await confirmSheet({ title: `${i18n("ui.250")}${u.name}?`, desc: i18n("ui.216"), confirm: i18n("ui.extra40") }))) return;
      try {
        await call("DELETE", "/api/admin/users/" + encodeURIComponent(u.id));
        toast(i18n("ui.342"));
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
    <h3>${i18n("ui.193")}${esc(u.name)}</h3>
    <p class="desc">${i18n("ui.192")}</p>
    <form>
      <div data-grants></div>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.188")}</button>
        <button type="submit" class="btn primary">${i18n("ui.117")}</button>
      </div>
    </form>`, { wide: true });
  const read = grantsEditor($("[data-grants]", sheet), u.grants, nodes);
  $("form", sheet).onsubmit = (e) => {
    e.preventDefault();
    busy($("button[type=submit]", e.target), async () => {
      await call("PUT", `/api/admin/users/${encodeURIComponent(u.id)}/grants`, { grants: read() });
      toast(i18n("ui.336"));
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
      const key = a.via || i18n("ui.024") + hostPort(a.url);
      if (!m.has(key)) m.set(key, { key, via: a.via || "", users: [] });
      m.get(key).users.push({ node: n, url: a.url });
    }
  }
  return [...m.values()];
}

function nodeBox(n) {
  const host = n.id === D.control_node;
  const kinds = [...new Set(n.addrs.filter((a) => !isLoopback(a.url)).map((a) => a.kind))];
  const state = n.online ? i18n("ui.366") : i18n("ui.extra41") + fmtAgo(n.last_seen);
  return `
    <button type="button" class="mbox${host ? " host" : ""}${n.online ? "" : " off"}" data-node="${esc(n.id)}" aria-label="${esc(n.name)}${n.self ? i18n("ui.extra42") : ""}: ${esc(state)}. ${i18n("ui.247")}">
      <span class="mbox-top"><span class="ico${host ? " yellow" : ""}">${svg("monitor")}</span><span class="mbox-role">${host ? i18n("ui.371") : "tham gia"}</span><span class="dot${n.online ? " on" : ""}"></span></span>
      <span class="mbox-name">${esc(n.name)}</span>
      <span class="mbox-sub">${esc(state)}</span>
      ${n.self ? `<span class="badge me">${i18n("ui.368")}</span>` : ""}
      ${kinds.length ? `<span class="mbox-routes">${kinds.map((k) => `<span class="rchip" title="${esc(P.label(k))}">${svg(ROUTE_ICON[k] || "pin")}</span>`).join("")}</span>` : ""}
    </button>`;
}

function relayBox(r, i) {
  return `
    <button type="button" class="mbox relay" data-relay="${i}" aria-label="${i18n("ui.168")} ${esc(r.via ? shortVia(r.via) : "")}: ${r.users.length} ${i18n("ui.278")}. ${i18n("ui.247")}">
      <span class="mbox-top"><span class="ico">${svg("server")}</span><span class="mbox-role">relay</span></span>
      <span class="mbox-name">${esc(r.via ? shortVia(r.via) : i18n("ui.261"))}</span>
      <span class="mbox-sub">${r.users.length} ${i18n("ui.278")}</span>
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
  const out = [];
  const host = $(".mbox.host", dg);
  const members = nodes.filter((n) => n.id !== D.control_node);
  if (host) {
    members.forEach((n, i) => {
      const el = $(`[data-node="${CSS.escape(n.id)}"]`, dg);
      if (!el) return;
      const d = curve(at(host, "bottom", (i + 1) / (members.length + 1)), at(el, "top"));
      const draw = n.online && animate;
      out.push(`<path class="wire${draw ? " draw" : n.online ? "" : " off"}" d="${d}"${draw ? ' pathLength="1"' : ""}/>`);
      if (n.online) out.push(`<path class="wire-flow" d="${d}" pathLength="100"/>`);
    });
  }
  relays.forEach((r, ri) => {
    const rel = $(`[data-relay="${ri}"]`, dg);
    r.users.forEach((u, i) => {
      const el = $(`[data-node="${CSS.escape(u.node.id)}"]`, dg);
      if (!el || !rel) return;
      const d = curve(at(el, "bottom", 0.7), at(rel, "top", (i + 1) / (r.users.length + 1)));
      out.push(`<path class="wire relay${u.node.online ? "" : " off"}${animate ? " fade" : ""}" d="${d}"/>`);
    });
  });
  svgEl.innerHTML = out.join("");
}

async function pageMachines(view) {
  let last = "";
  let first = true;
  let observer;
  const draw = async () => {
    const { nodes } = await call("GET", "/api/admin/nodes");
    const sig = JSON.stringify(nodes.map((n) => (n.online ? { ...n, last_seen: 0 } : { ...n, ago: fmtAgo(n.last_seen) })));
    if (sig === last || !view.isConnected) return;
    last = sig;
    const host = nodes.find((n) => n.id === D.control_node);
    const members = nodes.filter((n) => n !== host);
    const relays = relaysOf(nodes);
    view.innerHTML = `
      <section class="section card">
        ${head("network", i18n("ui.128"), `<button type="button" class="btn primary small" id="add-node">${svg("plus")}${i18n("ui.186")}</button>`)}
        <div class="diagram${first ? "" : " calm"}" role="group" aria-label="${i18n("ui.174")}">
          <svg class="wires" aria-hidden="true"></svg>
          <div class="lane">
            <span class="lane-label">${i18n("ui.281")}</span>
            <div class="lane-boxes">${host ? nodeBox(host) : ""}</div>
          </div>
          <div class="lane">
            <span class="lane-label">${i18n("ui.280")}</span>
            <div class="lane-boxes">${members.length ? members.map(nodeBox).join("") : `<button type="button" class="mbox ghost" id="ghost-add">${svg("plus")}<span>${i18n("ui.187")}</span></button>`}</div>
          </div>
          ${relays.length ? `
          <div class="lane">
            <span class="lane-label">relay</span>
            <div class="lane-boxes">${relays.map(relayBox).join("")}</div>
          </div>` : ""}
        </div>
        <ul class="legend" aria-label="${i18n("ui.043")}">
          <li><svg viewBox="0 0 34 10" aria-hidden="true"><path class="wire" d="M2 5c10-3 20 3 30 0"/></svg>${i18n("ui.382")}</li>
          ${relays.length ? `<li><svg viewBox="0 0 34 10" aria-hidden="true"><path class="wire relay" d="M2 5c10-3 20 3 30 0"/></svg>${i18n("ui.301")}relay</li>` : ""}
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
  const t = setInterval(() => !sheetClose && draw().catch(() => {}), 10000);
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
      <div class="sheet-title"><div class="name">${esc(n.name)}</div><div class="meta">${host ? i18n("ui.137") : i18n("ui.136")}${n.self ? ` · ${i18n("ui.368")}` : ""}</div></div>
    </div>
    <dl class="facts">
      <div><dt>${i18n("ui.309")}</dt><dd><span class="dot${n.online ? " on" : ""}"></span> ${n.online ? i18n("ui.320") : i18n("ui.243") + esc(fmtAgo(n.last_seen))}</dd></div>
      <div><dt>${i18n("ui.298")}</dt><dd>${esc(n.version || i18n("ui.261"))}</dd></div>
      <div><dt>tham gia</dt><dd>${esc(fmtAgo(n.joined))}</dd></div>
    </dl>
    ${copyRow(i18n("ui.283"), n.id)}
    <p class="kv">${i18n("ui.377")}</p>
    ${addrs.length ? addrs.map((a) => copyRow(P.label(a.kind) + (a.via ? " · " + shortVia(a.via) : ""), a.url)).join("") : `<p class="empty-line">${i18n("ui.047")}</p>`}
    <div class="sheet-buttons">
      <button type="button" class="btn" data-access>${svg("globe")}${i18n("ui.205")}</button>
      ${n.self ? `<button type="button" class="btn" data-cancel>${i18n("ui.249")}</button>` : `<button type="button" class="btn" data-${i18n("ui.268")}s>${svg("folder")}${i18n("ui.151")}</button>`}
    </div>
    ${host ? "" : `<button type="button" class="link-btn danger sheet-danger" data-remove>${svg("trash")}${i18n("ui.077")}</button>`}`, { wide: true });
  $("[data-access]", sheet).onclick = () => (n.self ? (closeSheet(), (location.hash = "access")) : openNode(n, "/__syncem/manage#access"));
  const files = $("[data-files]", sheet);
  if (files) files.onclick = () => openNode(n, "/");
  const remove = $("[data-remove]", sheet);
  if (remove) remove.onclick = async () => {
    if (!(await confirmSheet({ title: `${i18n("ui.076")}${n.name}?`, desc: i18n("ui.138"), confirm: i18n("ui.extra45") }))) return;
    try {
      await call("DELETE", "/api/admin/nodes/" + encodeURIComponent(n.id));
      toast(i18n("ui.334"));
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
      <div class="sheet-title"><div class="name">${i18n("ui.168")} ${esc(r.via ? shortVia(r.via) : "")}</div><div class="meta">${i18n("ui.041")}</div></div>
    </div>
    ${r.via ? copyRow(i18n("ui.379"), r.via) : `<p class="hint">${i18n("ui.129")}</p>`}
    <p class="kv">${i18n("ui.279")}</p>
    ${r.users.map((u) => copyRow(`${u.node.name} · ${u.node.online ? i18n("ui.366") : i18n("ui.316")}`, u.url)).join("")}
    <p class="hint">${i18n("ui.062")}</p>
    <div class="sheet-buttons"><button type="button" class="btn" data-cancel>${i18n("ui.249")}</button></div>`, { wide: true });
}

async function openNode(n, next) {
  toast(i18n("ui.328"));
  const b = await best(n.addrs, n.id);
  if (!b) return toast(`${i18n("ui.104")}${n.name}${i18n("ui.015")}`, true);
  P.handoff(b.url, next);
}

function joinSheet() {
  const addrs = D.addrs || [];
  const sheet = openSheet(`
    <h3>${i18n("ui.186")}</h3>
    <p class="desc">${i18n("ui.132")}</p>
    <form>
      ${addrs.map((a) => `<label class="tick"><input type="checkbox" name="url" value="${esc(a.url)}"${isLoopback(a.url) ? "" : " checked"}> ${esc(P.label(a.kind))}: ${esc(a.url)}</label>`).join("")}
      <label class="f"><span>${i18n("ui.378")}</span><input name="other" placeholder="http://192.168.1.10:7460" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>${i18n("ui.188")}</button>
        <button type="submit" class="btn primary">${i18n("ui.230")}</button>
      </div>
    </form>`, { wide: true });
  const f = $("form", sheet);
  f.onsubmit = (e) => {
    e.preventDefault();
    const urls = $$("input[name=url]:checked", f).map((i) => i.value);
    if (f.other.value.trim()) urls.push(f.other.value.trim());
    if (!urls.length) return toast(i18n("ui.055"), true);
    busy($("button[type=submit]", f), async () => {
      const res = await call("POST", "/api/admin/join-codes", { urls });
      openSheet(`
        <h3>${i18n("ui.140")}</h3>
        ${copyBox(res.code, i18n("ui.extra47"))}
        <p class="hint">${i18n("ui.066")}${esc(fmtLeft(res.expires))}.</p>
        <ol class="steps">
          <li>${i18n("ui.058")}</li>
        </ol>
        ${copyBox(`curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sh -s -- --user --join ${res.code}`, i18n("ui.extra48"))}
        <ol class="steps" start="2">
          <li>${i18n("ui.085")}</li>
          <li>${i18n("ui.131")}</li>
        </ol>
        <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>${i18n("ui.249")}</button></div>`, { wide: true, onClose: render });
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
const tsBadge = (a) => !a.tailscale ? `<span class="badge">${i18n("ui.258")}</span>`
  : a.funnel ? `<span class="badge ok">${i18n("ui.265")}</span>` : '<span class="badge ok">trong tailnet</span>';

function tailscaleBody(a, name) {
  const port = a.port || "7460";
  if (!a.tailscale) {
    return `
      <p class="lead">${i18n("ui.162")}${esc(name)}${i18n("ui.003")}</p>
      ${copyBox(`tailscale serve --bg ${port}`, i18n("ui.275"))}`;
  }
  if (a.funnel) {
    return `
      <p class="lead">${i18n("ui.028")}<code>${esc(a.tailscale)}</code>${i18n("ui.004")}</p>
      <div class="warn-note">${i18n("ui.204")}</div>
      <h3>${i18n("ui.242")}</h3>
      ${a.foreground ? `<p class="hint">${i18n("ui.073")}<code>${i18n("ui.extra71")}</code>${i18n("ui.018")}</p>` : copyBox(offCmd(a.tailscale, port), i18n("ui.276"))}`;
  }
  return `
    <p class="lead">${i18n("ui.179")}<code>${esc(a.tailscale)}</code>.</p>
    <h3>${i18n("ui.153")}</h3>
    <p class="hint">${i18n("ui.155")}${esc(name)}${i18n("ui.006")}</p>
    ${!a.funnel_port ? `<div class="warn-note">${i18n("ui.071")}</div>`
      : `<p class="hint">${i18n("ui.072")}<code>tailscale serve status</code>${i18n("ui.013")}${esc(a.funnel_port)}${i18n("ui.002")}</p>
    ${copyBox(onCmd(a.funnel_port, port), i18n("ui.274"))}`}
    <p class="hint">${i18n("ui.122")}</p>`;
}

const addrRows = (addrs) => addrs.length ? addrs.map((x) => `
  <li class="item">
    <span class="ico small">${svg(ROUTE_ICON[x.kind] || "pin")}</span>
    <div class="item-main">
      <div class="item-sub">${esc(P.label(x.kind))} <span class="res" data-res="${esc(x.url)}"></span></div>
      <div class="item-title url">${esc(x.url)}</div>
    </div>
    <button type="button" class="icon-btn" data-copy="${esc(x.url)}" aria-label="${i18n("ui.172")} ${esc(x.url)}" title="${i18n("ui.172")}">${svg("copy")}</button>
  </li>`).join("") : `<li class="empty-line">${i18n("ui.048")}</li>`;

async function pageAccess(view, pre) {
  clearInterval(view.poll);
  view.gen = (view.gen || 0) + 1;
  const a = pre || await call("GET", "/api/node/access");
  if (!view.isConnected) return;
  const s = a.settings;
  const st = a.status;
  const advancedOn = [s.domain && i18n("ui.extra56"), s.relay_host && "relay", (s.extra || []).length && i18n("ui.extra57")].filter(Boolean);
  const advancedWarn = (s.domain && st.tls_error) || (s.relay_host && !st.relay_up);
  const live = (st) => {
    const hasCert = (h) => st.certificates.includes(h.split(":")[0]);
    const warn = (s.domain && st.tls_error) || (s.relay_host && !st.relay_up);
    return {
      "adv-badge": warn ? `<span class="badge warn">${i18n("ui.266")}</span>` : advancedOn.length ? `<span class="badge ok">${esc(advancedOn.join(", "))}</span>` : "",
      "domain-badge": s.domain ? (st.tls_error ? `<span class="badge warn">${i18n("ui.277")}</span>` : st.tls_addr ? `<span class="badge ok">${i18n("ui.367")}</span>` : "") : `<span class="badge">${i18n("ui.258")}</span>`,
      "relay-badge": s.relay_host ? (st.relay_up ? `<span class="badge ok">${i18n("ui.374")}</span>` : `<span class="badge warn">${i18n("ui.260")}</span>`) : `<span class="badge">${i18n("ui.258")}</span>`,
      "domain-state": s.domain ? `<p class="hint">${st.tls_error ? esc(i18n("ui.097") + st.tls_error) : hasCert(s.domain) ? i18n("ui.333") : i18n("ui.056")}</p>` : "",
      "relay-state": s.relay_host ? `<p class="hint">${st.relay_up ? (hasCert(s.relay_host) ? i18n("ui.333") : i18n("ui.056")) : esc(st.relay_error || i18n("ui.326"))}</p>` : "",
    };
  };
  const L = live(st);
  view.innerHTML = `
    <form id="access">
      <section class="section card">
        ${head("globe", `${i18n("ui.206")}${esc(s.name)}`)}
        <p class="lead">${i18n("ui.060")}${esc(s.name)}${i18n("ui.021")}</p>
        <label class="f"><span>${i18n("ui.312")}</span><input name="name" value="${esc(s.name)}" required autocomplete="off"></label>
      </section>

      ${fold({ id: "access-addrs", icon: "pulse", tint: "green", title: `${i18n("ui.357")}${s.name}`, meta: `<span id="addr-count">${count(a.addrs.length)}</span>`, open: true, body: `
        <p class="hint">${i18n("ui.111")}</p>
        <ul class="items" id="addrs">${addrRows(a.addrs)}</ul>
        <div class="actions"><button type="button" class="btn small" id="check">${svg("pulse")}${i18n("ui.110")}</button></div>` })}

      ${fold({ id: "access-tailscale", icon: "tailscale", title: "Tailscale", meta: `<span id="ts-badge">${tsBadge(a)}</span>`, open: true, body: `<div id="ts-body">${tailscaleBody(a, s.name)}</div>` })}

      ${fold({ id: "access-advanced", icon: "tune", tint: "yellow", title: i18n("ui.161"),
        meta: `<span id="adv-badge">${L["adv-badge"]}</span>`,
        open: !!advancedWarn, body: `
        <div class="sub">
          <h3><span class="ico small">${svg("link")}</span><span class="grow">${i18n("ui.220")}</span><span id="domain-badge">${L["domain-badge"]}</span></h3>
          <p class="hint">${i18n("ui.210")}${esc(s.name)}${i18n("ui.016")}</p>
          <div class="cols">
            <label class="f"><span>${i18n("ui.extra56")}</span><input name="domain" value="${esc(s.domain || "")}" placeholder="${i18n("ui.268")}s.example.com" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
            <label class="f"><span>${i18n("ui.267")}${esc(s.name)}</span><input name="tls_addr" value="${esc(s.tls_addr || "")}" placeholder="443" inputmode="numeric" autocomplete="off"></label>
          </div>
          <div id="domain-state">${L["domain-state"]}</div>
        </div>
        <div class="sub">
          <h3><span class="ico small">${svg("server")}</span><span class="grow">${i18n("ui.168")}</span><span id="relay-badge">${L["relay-badge"]}</span></h3>
          <p class="hint">${i18n("ui.089")}${esc(s.name)}${i18n("ui.008")}<code>syncem relay</code>${i18n("ui.014")}</p>
          <label class="f"><span>pairing code</span><input name="relay_code" value="${esc(s.relay_code || "")}" placeholder="sr1...." autocomplete="off" autocapitalize="off" spellcheck="false"></label>
          <label class="f"><span>${i18n("ui.311")}</span><input name="relay_host" value="${esc(s.relay_host || "")}" placeholder="pc.example.com" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
          <div id="relay-state">${L["relay-state"]}</div>
        </div>
        <div class="sub">
          <h3><span class="ico small">${svg("pin")}</span><span class="grow">${i18n("ui.358")}</span></h3>
          <p class="hint">${i18n("ui.160")}${esc(s.name)}${i18n("ui.020")}</p>
          <label class="f"><textarea name="extra" rows="3" placeholder="http://192.168.1.10:7460" aria-label="${i18n("ui.358")}" spellcheck="false" autocapitalize="off">${esc((s.extra || []).join("\n"))}</textarea></label>
        </div>` })}

      <div class="savebar" hidden><p class="warn-note" id="stale" hidden>${i18n("ui.059")} <button type="button" class="link-btn" id="reload">${i18n("ui.238")}</button></p><button type="submit" class="btn primary">${i18n("ui.119")}</button></div>
    </form>`;

  const f = $("#access", view);
  const saved = new FormData(f);
  const dirty = () => [...new FormData(f)].some(([k, v]) => saved.get(k) !== v);
  f.oninput = () => ($(".savebar", f).hidden = !dirty());
  let stale = false;
  $("#reload", f).onclick = () => pageAccess(view);
  f.onsubmit = (e) => {
    e.preventDefault();
    if (stale) return;
    busy($("button[type=submit]", f), async () => {
      await call("PUT", "/api/node/access", {
        name: f.name.value, domain: f.domain.value, tls_addr: f.tls_addr.value,
        relay_code: f.relay_code.value, relay_host: f.relay_host.value,
        extra: f.extra.value.split("\n").map((x) => x.trim()).filter(Boolean),
        base: s,
      });
      toast(i18n("ui.336"));
      D.node_name = f.name.value.trim();
      await pageAccess(view);
    });
  };
  bindCopy(view);
  const key = (x) => JSON.stringify([x.tailscale, x.funnel, x.funnel_port, x.addrs, x.status]);
  let last = key(a);
  D.addrs = a.addrs;
  let shown = a.addrs;
  const gen = view.gen;
  let seq = 0;
  view.poll = setInterval(async () => {
    const mine = ++seq;
    const b = await call("GET", "/api/node/access").catch(() => null);
    if (!b || mine !== seq || gen !== view.gen || !view.isConnected) return;
    if (JSON.stringify(b.settings) !== JSON.stringify(s)) {
      if (!dirty()) return pageAccess(view, b);
      stale = true;
      $("#stale", f).hidden = false;
      $("button[type=submit]", f).hidden = true;
      return;
    }
    if (key(b) === last) return;
    last = key(b);
    D.addrs = b.addrs;
    for (const [id, html] of Object.entries(live(b.status))) $(`#${id}`, view).innerHTML = html;
    $("#ts-badge", view).innerHTML = tsBadge(b);
    $("#ts-body", view).innerHTML = tailscaleBody(b, s.name);
    bindCopy($("#ts-body", view));
    if (JSON.stringify(b.addrs) !== JSON.stringify(shown)) {
      shown = b.addrs;
      $("#addr-count", view).innerHTML = count(b.addrs.length);
      $("#addrs", view).innerHTML = addrRows(b.addrs);
      bindCopy($("#addrs", view));
    }
  }, 15000);
  stopTimers.push(() => clearInterval(view.poll));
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

const PAGES = { account: pageAccount, users: pageUsers, machines: pageMachines, access: pageAccess };

/* ---------- start ---------- */

$("#logout").title = `${i18n("ui.351")} (${D.user})`;
$("#logout").onclick = () => (location.href = "/logout");
$("#foot").textContent = `${D.node_name}${D.control ? ` · ${i18n("ui.281")}` : ""} · syncem ${D.version}`;
window.addEventListener("hashchange", render);
render();

function decodeBase64(b64) {
  const bin = atob(b64);
  return new TextDecoder().decode(Uint8Array.from(bin, (c) => c.charCodeAt(0)));
}
