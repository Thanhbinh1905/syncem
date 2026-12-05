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
};
const svg = (name, cls = "") => `<svg viewBox="0 0 24 24"${cls ? ` class="${cls}"` : ""} aria-hidden="true">${ICON[name]}</svg>`;
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

const TABS = [
  { id: "account", label: "Tài khoản", icon: "user", control: true },
  { id: "users", label: "Người dùng", icon: "users", admin: true, control: true },
  { id: "machines", label: "Máy", icon: "network", admin: true, control: true },
  { id: "access", label: "Truy cập", icon: "globe", admin: true },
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
    throw new Error("Không kết nối được tới máy, thử lại nhé.");
  }
  if (r.status === 401) {
    location.href = "/login?next=" + encodeURIComponent(location.pathname + location.hash);
    throw new Error("Phiên đăng nhập đã hết hạn.");
  }
  if (r.status === 204) return null;
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(data.error || `Lỗi ${r.status}`);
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
  if (!unix) return "chưa bao giờ";
  const s = Math.round(Date.now() / 1000 - unix);
  if (s < 60) return "vừa xong";
  if (s < 3600) return `${Math.floor(s / 60)} phút trước`;
  if (s < 86400) return `${Math.floor(s / 3600)} giờ trước`;
  if (s < 30 * 86400) return `${Math.floor(s / 86400)} ngày trước`;
  return new Date(unix * 1000).toLocaleDateString(document.documentElement.lang === "en" ? "en-US" : "vi-VN");
}

function fmtLeft(unix) {
  const s = unix - Date.now() / 1000;
  if (s <= 0) return "đã hết hạn";
  if (s < 3600) return `còn ${Math.max(1, Math.floor(s / 60))} phút`;
  if (s < 86400) return `còn ${Math.round(s / 3600)} giờ`;
  return `còn ${Math.round(s / 86400)} ngày`;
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
  toast("Đã sao chép");
}

const copyBox = (value, label) => `
  <div class="copy">
    <div class="secret" data-copy-value>${esc(value)}</div>
    <button type="button" class="icon-btn" data-copy="${esc(value)}" aria-label="Sao chép ${esc(label)}" title="Sao chép">${svg("copy")}</button>
  </div>`;

const copyRow = (label, value) => `
  <div class="crow">
    <div class="crow-main"><span class="crow-l">${esc(label)}</span><span class="crow-v">${esc(value)}</span></div>
    <button type="button" class="icon-btn" data-copy="${esc(value)}" aria-label="Sao chép ${esc(label)}" title="Sao chép">${svg("copy")}</button>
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
        <button type="button" class="btn" data-cancel>Thôi</button>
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
  view.innerHTML = `<section class="section card"><p class="lead"><span class="spin"></span>Đang chuyển sang máy điều khiển...</p></section>`;
  const b = await best(D.control_urls || [], D.control_node);
  if (!b) {
    view.innerHTML = `<section class="section card"><h2>Không tới được máy điều khiển</h2>
      <p class="lead">Tài khoản, người dùng và danh sách máy được quản lý trên máy điều khiển. Máy đó đang tắt hoặc không có đường nào tới được từ đây.</p>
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
    return `<a class="${cls}" href="#${t.id}" aria-label="${esc(t.label)}${far ? " (mở trên máy điều khiển)" : ""}"${far ? ` data-far="${t.id}" title="Mở trên máy điều khiển"` : ""}${t.id === tab.id ? ' aria-current="page"' : ""}>${svg(t.icon)}<span class="tab-l">${esc(t.label)}</span>${far ? svg("out", "far") : ""}</a>`;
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
  view.innerHTML = `<section class="section card"><p class="lead"><span class="spin"></span>Đang tải...</p></section>`;
  PAGES[tab.id](view).catch((err) => {
    view.innerHTML = `<section class="section card"><h2>Không tải được</h2><p class="lead">${esc(err.message)}</p></section>`;
  });
}

/* ---------- account ---------- */

const kindName = (s) => (s.kind === "browser" ? "Trình duyệt" : s.scope ? "Token giới hạn" : "Token");

async function pageAccount(view) {
  const [mine, nodes] = await Promise.all([call("GET", "/api/me/sessions"), call("GET", "/api/nodes")]);
  const browsers = mine.sessions.filter((s) => s.kind === "browser");
  const tokens = mine.sessions.filter((s) => s.kind !== "browser");
  const nodeName = (id) => nodes.nodes.find((n) => n.id === id)?.name || "máy đã gỡ";
  const sessionItem = (s) => `
    <li class="item">
      <div class="item-main">
        <div class="item-title">${esc(s.name || kindName(s))}${s.id === mine.current ? ' <span class="badge ok">phiên này</span>' : ""}</div>
        <div class="item-sub">${esc(kindName(s))}${s.scope ? ` · ${esc(nodeName(s.scope.node_id))}: /${esc(s.scope.path === "." ? "" : s.scope.path)} (${s.scope.access === "read" ? "chỉ đọc" : "đọc và ghi"})` : ""}</div>
        <div class="item-sub">Dùng ${esc(fmtAgo(s.last_seen || s.created))}${s.last_ip ? " · " + esc(s.last_ip) : ""}${s.expires ? " · " + esc(fmtLeft(s.expires)) : ""}</div>
      </div>
      <button type="button" class="link-btn danger" data-end="${esc(s.id)}">${s.id === mine.current ? "Đăng xuất" : s.kind === "browser" ? "Đăng xuất" : "Thu hồi"}</button>
    </li>`;
  view.innerHTML = `
    <section class="section card hero">
      <span class="avatar" aria-hidden="true">${esc([...D.user][0] || "?")}</span>
      <div class="hero-main">
        <h2>Xin chào, ${esc(D.user)} ${D.admin ? '<span class="badge admin">admin</span>' : ""}</h2>
        <p class="lead">${D.admin ? "Bạn thấy mọi máy và mọi thư mục." : "Bạn thấy những thư mục admin đã chia sẻ cho bạn."}</p>
      </div>
    </section>

    <div class="tiles">
      <button type="button" class="tile" id="pw-open"><span class="ico">${svg("key")}</span><span class="tile-t"><span class="hl">Đổi mật khẩu</span></span><span class="tile-s">Mọi phiên khác bị đăng xuất</span></button>
      <button type="button" class="tile" id="new-mount"><span class="ico yellow">${svg("drive")}</span><span class="tile-t"><span class="hl">Gắn ổ đĩa</span></span><span class="tile-s">Finder, File Explorer, Files</span></button>
      <button type="button" class="tile" id="new-agent"><span class="ico green">${svg("term")}</span><span class="tile-t"><span class="hl">Token cho agent</span></span><span class="tile-s">Cho CLI và script</span></button>
    </div>

    ${fold({ id: "acc-tokens", icon: "term", tint: "green", title: "Token đang dùng", meta: count(tokens.length),
      body: tokens.length ? `<ul class="items">${tokens.map(sessionItem).join("")}</ul>` : '<p class="empty-line">Chưa có token nào.</p>' })}
    ${fold({ id: "acc-devices", icon: "phone", title: "Thiết bị đang đăng nhập", meta: count(browsers.length), open: true,
      body: `<ul class="items">${browsers.map(sessionItem).join("")}</ul>` })}`;

  $("#pw-open").onclick = passwordSheet;
  $$("[data-end]", view).forEach((b) => (b.onclick = async () => {
    const s = mine.sessions.find((x) => x.id === b.dataset.end);
    const self = s.id === mine.current;
    const ok = await confirmSheet({
      title: self ? "Đăng xuất khỏi trình duyệt này?" : s.kind === "browser" ? "Đăng xuất thiết bị này?" : "Thu hồi token này?",
      desc: s.kind === "browser" ? "Thiết bị sẽ phải đăng nhập lại." : "Agent hoặc ổ đĩa đang dùng token này sẽ mất quyền ngay.",
      confirm: self || s.kind === "browser" ? "Đăng xuất" : "Thu hồi",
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
}

function passwordSheet() {
  const sheet = openSheet(`
    <h3>Đổi mật khẩu</h3>
    <p class="desc">Mọi phiên khác sẽ bị đăng xuất, kể cả token.</p>
    <form>
      <input type="text" name="username" value="${esc(D.user)}" autocomplete="username" hidden>
      <label class="f"><span>mật khẩu hiện tại</span><input type="password" name="old" autocomplete="current-password" required></label>
      <label class="f"><span>mật khẩu mới (ít nhất 8 ký tự)</span><input type="password" name="new" autocomplete="new-password" minlength="8" required></label>
      <label class="f"><span>nhập lại</span><input type="password" name="confirm" autocomplete="new-password" minlength="8" required></label>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>Thôi</button>
        <button type="submit" class="btn primary">Đổi</button>
      </div>
    </form>`);
  const f = $("form", sheet);
  f.old.focus();
  f.onsubmit = (e) => {
    e.preventDefault();
    if (f.new.value !== f.confirm.value) return toast("Hai mật khẩu mới chưa giống nhau.", true);
    busy($("button[type=submit]", f), async () => {
      await call("POST", "/api/me/password", { old: f.old.value, new: f.new.value });
      toast("Đã đổi mật khẩu");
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
    <h3>${mount ? "Gắn ổ đĩa" : "Token cho agent"}</h3>
    <p class="desc">${mount ? "Tạo một mật khẩu riêng cho ổ đĩa. Thu hồi lúc nào cũng được mà không đổi mật khẩu chính." : "Agent dùng token này thay cho mật khẩu của bạn."}</p>
    <form>
      <label class="f"><span>tên gợi nhớ</span><input name="name" placeholder="${mount ? "MacBook Finder" : "Agent của tôi"}" autocomplete="off"></label>
      <label class="f"><span>máy</span><select name="node">${nodeOptions(nodes, self?.id)}</select></label>
      <label class="tick"><input type="checkbox" name="limit"> Chỉ cho dùng một thư mục</label>
      <div class="cols" data-limit hidden>
        <label class="f"><span>thư mục</span><input name="path" placeholder="/Photos" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
        <label class="f"><span>quyền</span><select name="access"><option value="write">Đọc và ghi</option><option value="read">Chỉ đọc</option></select></label>
      </div>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>Thôi</button>
        <button type="submit" class="btn primary">Tạo</button>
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
      <h3>Ổ đĩa của ${esc(node?.name || "máy này")}</h3>
      <div class="warn-note">Token chỉ hiện một lần. Lưu vào trình quản lý mật khẩu hoặc gắn ổ ngay.</div>
      <p class="kv">địa chỉ</p>
      ${list.length > 1 ? `<label class="f"><select name="addr">${list.map((a) => `<option value="${esc(a.url)}">${esc(P.label(a.kind))}: ${esc(a.url)}</option>`).join("")}</select></label>` : ""}
      <div data-url>${copyBox((list[0]?.url || location.origin) + "/dav/", "địa chỉ")}</div>
      <p class="kv">tên đăng nhập</p>${copyBox(res.user, "tên đăng nhập")}
      <p class="kv">mật khẩu</p>${copyBox(res.token, "token")}
      <ul class="steps">
        <li><b>macOS:</b> Finder → Go → Connect to Server (⌘K), dán địa chỉ.</li>
        <li><b>Windows:</b> File Explorer → This PC → Map network drive → "Connect to a Web site", dán địa chỉ.</li>
        <li><b>iPhone, iPad:</b> app Files chỉ gắn được SMB; dùng một app có WebDAV (như Documents hay FE File Explorer) và thêm địa chỉ này.</li>
        <li><b>Linux:</b> Files → Other Locations, gõ <code>davs://</code> thay cho <code>https://</code>.</li>
      </ul>
      <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>Xong</button></div>`, { wide: true, onClose: render });
    const sel = $("select[name=addr]", sheet);
    if (sel) sel.onchange = () => {
      $("[data-url]", sheet).innerHTML = copyBox(sel.value + "/dav/", "địa chỉ");
      bindCopy(sheet);
    };
    return;
  }
  const server = list[0]?.url || location.origin;
  openSheet(`
    <h3>Token cho agent</h3>
    <div class="warn-note">Token chỉ hiện một lần.</div>
    ${copyBox(res.token, "token")}
    <p class="kv">dùng với syncem CLI hoặc skill của agent:</p>
    ${copyBox(`export SYNCEM_SERVER=${shq(server)}\nexport SYNCEM_TOKEN=${shq(res.token)}`, "biến môi trường")}
    <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>Xong</button></div>`, { wide: true, onClose: render });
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
      <label class="f g-node"><span>máy</span><select name="node">${nodeOptions(nodes, g.node_id)}</select></label>
      <label class="f g-path"><span>thư mục</span><input name="path" value="${esc(g.path && g.path !== "." ? "/" + g.path : "/")}" placeholder="/ (cả ổ)" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
      <label class="f g-access"><span>quyền</span><select name="access"><option value="read"${g.access === "read" ? " selected" : ""}>Đọc</option><option value="write"${g.access !== "read" ? " selected" : ""}>Ghi</option></select></label>
      <label class="f g-quota"><span>giới hạn</span><span class="quota"><input name="quota" type="number" min="0" step="any" inputmode="decimal" value="${esc(qv)}" placeholder="∞" title="Để trống là không giới hạn"><select name="unit" aria-label="Đơn vị">${Object.keys(UNITS).map((u) => `<option${u === qu ? " selected" : ""}>${u}</option>`).join("")}</select></span></label>
      <button type="button" class="icon-btn" data-drop aria-label="Bỏ quyền này" title="Bỏ quyền này">${svg("close")}</button>
    </div>`;
}

function grantsEditor(box, grants, nodes) {
  box.innerHTML = `<div class="grants"></div><button type="button" class="link-btn" data-add>+ Thêm thư mục</button>`;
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
  return `${n ? n.name : "máy đã gỡ"}: /${g.path === "." ? "" : g.path} (${g.access === "read" ? "đọc" : "ghi"}${g.quota ? ", tối đa " + fmtSize(g.quota) : ""})`;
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
    ${bases.length > 1 ? `<label class="f"><span>người nhận mở bằng địa chỉ</span><select name="base">${bases.map((b) => `<option value="${esc(b.url)}">${esc(b.kind === "current" ? "Địa chỉ đang mở" : P.label(b.kind))}: ${esc(b.url)}</option>`).join("")}</select></label>` : ""}
    <div data-link>${copyBox(link(bases[0].url), "đường link")}</div>
    <p class="hint" data-reach></p>
    <div class="sheet-buttons">
      ${navigator.share ? `<button type="button" class="btn" data-share>${svg("share")}Gửi</button>` : ""}
      <button type="button" class="btn primary" data-cancel>Xong</button>
    </div>`, { wide: true, onClose: render });
  const sel = $("select[name=base]", sheet);
  const reach = (url) => {
    const kind = bases.find((b) => b.url === url)?.kind;
    $("[data-reach]", sheet).textContent = "Dùng được một lần, hết hạn sau 7 ngày. " + (
      kind === "tailscale" ? "Người nhận phải cùng tailnet với bạn mới mở được."
        : kind === "extra" || kind === "current" ? "Người nhận phải tới được địa chỉ này."
          : "Người nhận không cần cài Tailscale, nhưng phải tới được địa chỉ này. Kiểm tra ở tab Truy cập.");
  };
  reach(bases[0].url);
  if (sel) sel.onchange = () => {
    $("[data-link]", sheet).innerHTML = copyBox(link(sel.value), "đường link");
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
        <div class="item-title">${esc(u.name)}${u.id === D.user_id ? ' <span class="badge me">bạn</span>' : ""}${u.role === "admin" ? ' <span class="badge admin">admin</span>' : ""}${u.locked ? ' <span class="badge warn">đã khoá</span>' : ""}</div>
        ${u.role === "admin" ? '<div class="item-sub">Mọi máy, mọi thư mục</div>' : u.grants.length ? u.grants.map((g) => `<div class="item-sub">${esc(grantText(g, N))}</div>`).join("") : '<div class="item-sub">Chưa được chia sẻ thư mục nào</div>'}
      </div>
      <button type="button" class="icon-btn" data-user="${esc(u.id)}" aria-label="Tuỳ chọn cho ${esc(u.name)}">${svg("more")}</button>
    </li>`;
  view.innerHTML = `
    <section class="section card">
      ${head("users", "Người dùng", `<button type="button" class="btn primary small" id="invite">${svg("plus")}Mời người</button>`)}
      <ul class="items">${users.users.map(userItem).join("")}</ul>
    </section>
    ${fold({ id: "users-invites", icon: "mail", tint: "yellow", title: "Lời mời đang chờ", meta: count(invites.invites.length), open: invites.invites.length > 0,
      body: invites.invites.length ? `<ul class="items">${invites.invites.map((i) => `
        <li class="item">
          <div class="item-main">
            <div class="item-title">${esc(i.name)}${i.user_id ? ' <span class="badge">đặt lại mật khẩu</span>' : i.role === "admin" ? ' <span class="badge admin">admin</span>' : ""}</div>
            <div class="item-sub">Tạo ${esc(fmtAgo(i.created))} · ${esc(fmtLeft(i.expires))}</div>
          </div>
          <button type="button" class="link-btn danger" data-uninvite="${esc(i.id)}">Huỷ</button>
        </li>`).join("")}</ul>` : '<p class="empty-line">Không có lời mời nào.</p>' })}
    ${fold({ id: "users-sessions", icon: "clock", title: "Mọi phiên đăng nhập", meta: count(sessions.sessions.length),
      body: `<ul class="items">${sessions.sessions.map((s) => `
        <li class="item">
          <div class="item-main">
            <div class="item-title">${esc(s.user_name)} · ${esc(s.name || kindName(s))}</div>
            <div class="item-sub">${esc(kindName(s))} · dùng ${esc(fmtAgo(s.last_seen || s.created))}${s.last_ip ? " · " + esc(s.last_ip) : ""}</div>
          </div>
          <button type="button" class="link-btn danger" data-kill="${esc(s.id)}">Kết thúc</button>
        </li>`).join("")}</ul>` })}`;

  $("#invite").onclick = () => inviteSheet(N);
  $$("[data-user]", view).forEach((b) => (b.onclick = () => userMenu(users.users.find((u) => u.id === b.dataset.user), N)));
  $$("[data-uninvite]", view).forEach((b) => (b.onclick = () => busy(b, async () => {
    await call("DELETE", "/api/admin/invites/" + encodeURIComponent(b.dataset.uninvite));
    render();
  })));
  $$("[data-kill]", view).forEach((b) => (b.onclick = async () => {
    const s = sessions.sessions.find((x) => x.id === b.dataset.kill);
    const ok = await confirmSheet({ title: `Kết thúc phiên của ${s.user_name}?`, desc: "Thiết bị hoặc agent đó sẽ mất quyền ngay, trên mọi máy.", confirm: "Kết thúc" });
    if (ok) busy(b, async () => {
      await call("DELETE", "/api/admin/sessions/" + encodeURIComponent(s.id));
      render();
    });
  }));
}

function inviteSheet(nodes) {
  const sheet = openSheet(`
    <h3>Mời người</h3>
    <p class="desc">Tạo đường link để họ tự đặt mật khẩu.</p>
    <form>
      <div class="cols">
        <label class="f"><span>tên đăng nhập</span><input name="name" required autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="em.yeu" pattern="[a-z0-9._\\-]{1,32}" title="Chữ thường không dấu, số, dấu chấm, gạch ngang hoặc gạch dưới"></label>
        <label class="f"><span>vai trò</span><select name="role"><option value="member">Thành viên</option><option value="admin">Admin (thấy mọi thứ)</option></select></label>
      </div>
      <div data-grants-wrap><p class="kv">thư mục được chia sẻ</p><div data-grants></div></div>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>Thôi</button>
        <button type="submit" class="btn primary">Tạo link</button>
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
      showLink(`Link mời ${res.invite.name}`, "Gửi link này cho người được mời.", res.token);
    });
  };
}

function userMenu(u, nodes) {
  const me = u.id === D.user_id;
  const items = [];
  if (u.role !== "admin") items.push({ label: "Sửa thư mục được chia sẻ", run: () => grantsSheet(u, nodes) });
  items.push({ label: "Tạo link đặt lại mật khẩu", run: async () => {
    try {
      const res = await call("POST", "/api/admin/invites", { user_id: u.id });
      showLink(`Đặt lại mật khẩu cho ${u.name}`, "Gửi link này cho họ. Mật khẩu cũ vẫn dùng được tới khi họ đặt mật khẩu mới.", res.token);
    } catch (err) {
      toast(err.message, true);
    }
  } });
  if (!me) {
    items.push({ label: u.role === "admin" ? "Chuyển thành thành viên" : "Cho làm admin", run: () => patchUser(u, { role: u.role === "admin" ? "member" : "admin" }, u.role === "admin" ? "Đã chuyển thành thành viên" : "Đã cho làm admin") });
    items.push({ label: u.locked ? "Mở khoá" : "Khoá tài khoản", run: async () => {
      if (!u.locked && !(await confirmSheet({ title: `Khoá ${u.name}?`, desc: "Họ bị đăng xuất khỏi mọi thiết bị và không đăng nhập được tới khi mở khoá.", confirm: "Khoá" }))) return;
      patchUser(u, { locked: !u.locked }, u.locked ? "Đã mở khoá" : "Đã khoá");
    } });
    items.push({ label: "Xoá tài khoản", danger: true, run: async () => {
      if (!(await confirmSheet({ title: `Xoá ${u.name}?`, desc: "Tài khoản, quyền và mọi phiên đăng nhập của họ bị xoá. File trên ổ vẫn giữ nguyên.", confirm: "Xoá" }))) return;
      try {
        await call("DELETE", "/api/admin/users/" + encodeURIComponent(u.id));
        toast("Đã xoá");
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
    <h3>Thư mục của ${esc(u.name)}</h3>
    <p class="desc">Thư mục con nằm trong thư mục được chia sẻ cũng thấy được. Không còn dòng nào nghĩa là không thấy gì.</p>
    <form>
      <div data-grants></div>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>Thôi</button>
        <button type="submit" class="btn primary">Lưu</button>
      </div>
    </form>`, { wide: true });
  const read = grantsEditor($("[data-grants]", sheet), u.grants, nodes);
  $("form", sheet).onsubmit = (e) => {
    e.preventDefault();
    busy($("button[type=submit]", e.target), async () => {
      await call("PUT", `/api/admin/users/${encodeURIComponent(u.id)}/grants`, { grants: read() });
      toast("Đã lưu");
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
      const key = a.via || "?" + hostPort(a.url);
      if (!m.has(key)) m.set(key, { key, via: a.via || "", users: [] });
      m.get(key).users.push({ node: n, url: a.url });
    }
  }
  return [...m.values()];
}

function nodeBox(n) {
  const host = n.id === D.control_node;
  const kinds = [...new Set(n.addrs.filter((a) => !isLoopback(a.url)).map((a) => a.kind))];
  const state = n.online ? "đang bật" : "tắt, " + fmtAgo(n.last_seen);
  return `
    <button type="button" class="mbox${host ? " host" : ""}${n.online ? "" : " off"}" data-node="${esc(n.id)}" aria-label="${esc(n.name)}${n.self ? " (đang kết nối)" : ""}: ${esc(state)}. Xem chi tiết">
      <span class="mbox-top"><span class="ico${host ? " yellow" : ""}">${svg("monitor")}</span><span class="mbox-role">${host ? "điều khiển" : "tham gia"}</span><span class="dot${n.online ? " on" : ""}"></span></span>
      <span class="mbox-name">${esc(n.name)}</span>
      <span class="mbox-sub">${esc(state)}</span>
      ${n.self ? '<span class="badge me">đang kết nối</span>' : ""}
      ${kinds.length ? `<span class="mbox-routes">${kinds.map((k) => `<span class="rchip" title="${esc(P.label(k))}">${svg(ROUTE_ICON[k] || "pin")}</span>`).join("")}</span>` : ""}
    </button>`;
}

function relayBox(r, i) {
  return `
    <button type="button" class="mbox relay" data-relay="${i}" aria-label="Relay ${esc(r.via ? shortVia(r.via) : "")}: ${r.users.length} máy. Xem chi tiết">
      <span class="mbox-top"><span class="ico">${svg("server")}</span><span class="mbox-role">relay</span></span>
      <span class="mbox-name">${esc(r.via ? shortVia(r.via) : "chưa rõ")}</span>
      <span class="mbox-sub">${r.users.length} máy</span>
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
        ${head("network", "Máy", `<button type="button" class="btn primary small" id="add-node">${svg("plus")}Thêm máy</button>`)}
        <div class="diagram${first ? "" : " calm"}" role="group" aria-label="Sơ đồ các máy">
          <svg class="wires" aria-hidden="true"></svg>
          <div class="lane">
            <span class="lane-label">máy điều khiển</span>
            <div class="lane-boxes">${host ? nodeBox(host) : ""}</div>
          </div>
          <div class="lane">
            <span class="lane-label">máy tham gia</span>
            <div class="lane-boxes">${members.length ? members.map(nodeBox).join("") : `<button type="button" class="mbox ghost" id="ghost-add">${svg("plus")}<span>Thêm máy đầu tiên</span></button>`}</div>
          </div>
          ${relays.length ? `
          <div class="lane">
            <span class="lane-label">relay</span>
            <div class="lane-boxes">${relays.map(relayBox).join("")}</div>
          </div>` : ""}
        </div>
        <ul class="legend" aria-label="Chú thích">
          <li><svg viewBox="0 0 34 10" aria-hidden="true"><path class="wire" d="M2 5c10-3 20 3 30 0"/></svg>đồng bộ tài khoản, quyền</li>
          ${relays.length ? `<li><svg viewBox="0 0 34 10" aria-hidden="true"><path class="wire relay" d="M2 5c10-3 20 3 30 0"/></svg>qua relay</li>` : ""}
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
      <div class="sheet-title"><div class="name">${esc(n.name)}</div><div class="meta">${host ? "Máy điều khiển" : "Máy tham gia"}${n.self ? " · đang kết nối" : ""}</div></div>
    </div>
    <dl class="facts">
      <div><dt>trạng thái</dt><dd><span class="dot${n.online ? " on" : ""}"></span> ${n.online ? "Đang bật" : "Tắt, lần cuối thấy " + esc(fmtAgo(n.last_seen))}</dd></div>
      <div><dt>phiên bản</dt><dd>${esc(n.version || "chưa rõ")}</dd></div>
      <div><dt>tham gia</dt><dd>${esc(fmtAgo(n.joined))}</dd></div>
    </dl>
    ${copyRow("mã máy", n.id)}
    <p class="kv">địa chỉ</p>
    ${addrs.length ? addrs.map((a) => copyRow(P.label(a.kind) + (a.via ? " · " + shortVia(a.via) : ""), a.url)).join("") : '<p class="empty-line">Chưa có địa chỉ nào ngoài chính máy đó.</p>'}
    <div class="sheet-buttons">
      <button type="button" class="btn" data-access>${svg("globe")}Truy cập</button>
      ${n.self ? `<button type="button" class="btn" data-cancel>Xong</button>` : `<button type="button" class="btn" data-files>${svg("folder")}Mở file</button>`}
    </div>
    ${host ? "" : `<button type="button" class="link-btn danger sheet-danger" data-remove>${svg("trash")}Gỡ khỏi hệ thống</button>`}`, { wide: true });
  $("[data-access]", sheet).onclick = () => (n.self ? (closeSheet(), (location.hash = "access")) : openNode(n, "/__syncem/manage#access"));
  const files = $("[data-files]", sheet);
  if (files) files.onclick = () => openNode(n, "/");
  const remove = $("[data-remove]", sheet);
  if (remove) remove.onclick = async () => {
    if (!(await confirmSheet({ title: `Gỡ ${n.name}?`, desc: "Máy đó ngừng nhận tài khoản và quyền ngay. File trên ổ của nó vẫn giữ nguyên. Muốn thêm lại thì cần mã tham gia mới.", confirm: "Gỡ" }))) return;
    try {
      await call("DELETE", "/api/admin/nodes/" + encodeURIComponent(n.id));
      toast("Đã gỡ");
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
      <div class="sheet-title"><div class="name">Relay ${esc(r.via ? shortVia(r.via) : "")}</div><div class="meta">Chuyển tiếp TLS, không giải mã</div></div>
    </div>
    ${r.via ? copyRow("địa chỉ relay", r.via) : '<p class="hint">Máy chạy bản cũ chưa báo địa chỉ relay.</p>'}
    <p class="kv">máy dùng relay này</p>
    ${r.users.map((u) => copyRow(`${u.node.name} · ${u.node.online ? "đang bật" : "tắt"}`, u.url)).join("")}
    <p class="hint">DNS của các tên miền trên cần trỏ về relay này.</p>
    <div class="sheet-buttons"><button type="button" class="btn" data-cancel>Xong</button></div>`, { wide: true });
}

async function openNode(n, next) {
  toast("Đang tìm đường nhanh nhất...");
  const b = await best(n.addrs, n.id);
  if (!b) return toast(`Không tới được ${n.name} từ thiết bị này.`, true);
  P.handoff(b.url, next);
}

function joinSheet() {
  const addrs = D.addrs || [];
  const sheet = openSheet(`
    <h3>Thêm máy</h3>
    <p class="desc">Máy mới tới máy điều khiển qua các địa chỉ:</p>
    <form>
      ${addrs.map((a) => `<label class="tick"><input type="checkbox" name="url" value="${esc(a.url)}"${isLoopback(a.url) ? "" : " checked"}> ${esc(P.label(a.kind))}: ${esc(a.url)}</label>`).join("")}
      <label class="f"><span>địa chỉ khác (nếu có)</span><input name="other" placeholder="http://192.168.1.10:7460" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
      <div class="sheet-buttons">
        <button type="button" class="btn" data-cancel>Thôi</button>
        <button type="submit" class="btn primary">Tạo mã</button>
      </div>
    </form>`, { wide: true });
  const f = $("form", sheet);
  f.onsubmit = (e) => {
    e.preventDefault();
    const urls = $$("input[name=url]:checked", f).map((i) => i.value);
    if (f.other.value.trim()) urls.push(f.other.value.trim());
    if (!urls.length) return toast("Chọn ít nhất một địa chỉ.", true);
    busy($("button[type=submit]", f), async () => {
      const res = await call("POST", "/api/admin/join-codes", { urls });
      openSheet(`
        <h3>Mã tham gia</h3>
        ${copyBox(res.code, "mã tham gia")}
        <p class="hint">Dùng một lần, ${esc(fmtLeft(res.expires))}.</p>
        <ol class="steps">
          <li>Cài syncem trên máy mới kèm mã này:</li>
        </ol>
        ${copyBox(`curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sh -s -- --user --join ${res.code}`, "lệnh cài")}
        <ol class="steps" start="2">
          <li>Hoặc nếu đã cài: mở trang syncem của máy mới, chọn "Tham gia hệ thống" và dán mã.</li>
          <li>Máy mới hiện ở đây sau vài giây. Sau đó vào Người dùng để chia sẻ thư mục trên máy đó.</li>
        </ol>
        <div class="sheet-buttons"><button type="button" class="btn primary" data-cancel>Xong</button></div>`, { wide: true, onClose: render });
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
const tsBadge = (a) => !a.tailscale ? '<span class="badge">chưa bật</span>'
  : a.funnel ? '<span class="badge ok">công khai qua Funnel</span>' : '<span class="badge ok">trong tailnet</span>';

function tailscaleBody(a, name) {
  const port = a.port || "7460";
  if (!a.tailscale) {
    return `
      <p class="lead">Nếu ${esc(name)} có Tailscale, chạy lệnh này để thiết bị cùng tailnet vào bằng HTTPS. syncem tự nhận ra trong vòng một phút.</p>
      ${copyBox(`tailscale serve --bg ${port}`, "lệnh bật Tailscale Serve")}`;
  }
  if (a.funnel) {
    return `
      <p class="lead">Ai có địa chỉ <code>${esc(a.tailscale)}</code> cũng mở được, không cần cài Tailscale.</p>
      <div class="warn-note">Trang đăng nhập đang mở ra cả Internet. Dùng mật khẩu mạnh cho mọi tài khoản.</div>
      <h3>Tắt Funnel ở địa chỉ này</h3>
      ${a.foreground ? `<p class="hint">Funnel này chạy từ một lệnh <code>tailscale serve</code> hoặc <code>tailscale funnel</code> đang mở trong terminal. Dừng lệnh đó (Ctrl+C) để tắt.</p>` : copyBox(offCmd(a.tailscale, port), "lệnh tắt Funnel")}`;
  }
  return `
    <p class="lead">Thiết bị cùng tailnet vào được qua <code>${esc(a.tailscale)}</code>.</p>
    <h3>Mở ra Internet bằng Funnel</h3>
    <p class="hint">Người không dùng Tailscale cũng vào được. Máy chủ Funnel chỉ chuyển tiếp dữ liệu đã mã hoá, Tailscale trên ${esc(name)} giải mã rồi chuyển cho syncem.</p>
    ${!a.funnel_port ? `<div class="warn-note">Funnel chỉ dùng cổng 443, 8443 hoặc 10000, và cả ba đều đang có dịch vụ khác. Giải phóng một cổng để mở riêng syncem, vì Funnel công khai mọi đường dẫn trên cổng đó.</div>`
      : `<p class="hint">Funnel công khai mọi đường dẫn trên một cổng và chỉ dùng cổng 443, 8443 hoặc 10000. Ngay trước khi chạy, kiểm tra bằng <code>tailscale serve status</code> rằng cổng ${esc(a.funnel_port)} chưa dùng hoặc chỉ phục vụ syncem.</p>
    ${copyBox(onCmd(a.funnel_port, port), "lệnh bật Funnel")}`}
    <p class="hint">Lần đầu, lệnh có thể in ra một link để cho phép Funnel trong admin console của Tailscale. DNS công khai cần vài phút mới nhận địa chỉ. Trang tự cập nhật khi syncem nhận ra thay đổi.</p>`;
}

const addrRows = (addrs) => addrs.length ? addrs.map((x) => `
  <li class="item">
    <span class="ico small">${svg(ROUTE_ICON[x.kind] || "pin")}</span>
    <div class="item-main">
      <div class="item-sub">${esc(P.label(x.kind))} <span class="res" data-res="${esc(x.url)}"></span></div>
      <div class="item-title url">${esc(x.url)}</div>
    </div>
    <button type="button" class="icon-btn" data-copy="${esc(x.url)}" aria-label="Sao chép ${esc(x.url)}" title="Sao chép">${svg("copy")}</button>
  </li>`).join("") : '<li class="empty-line">Chưa có địa chỉ nào ngoài loopback.</li>';

async function pageAccess(view, pre) {
  clearInterval(view.poll);
  view.gen = (view.gen || 0) + 1;
  const a = pre || await call("GET", "/api/node/access");
  if (!view.isConnected) return;
  const s = a.settings;
  const st = a.status;
  const advancedOn = [s.domain && "tên miền", s.relay_host && "relay", (s.extra || []).length && "địa chỉ khác"].filter(Boolean);
  const advancedWarn = (s.domain && st.tls_error) || (s.relay_host && !st.relay_up);
  const live = (st) => {
    const hasCert = (h) => st.certificates.includes(h.split(":")[0]);
    const warn = (s.domain && st.tls_error) || (s.relay_host && !st.relay_up);
    return {
      "adv-badge": warn ? '<span class="badge warn">cần xem</span>' : advancedOn.length ? `<span class="badge ok">${esc(advancedOn.join(", "))}</span>` : "",
      "domain-badge": s.domain ? (st.tls_error ? '<span class="badge warn">lỗi</span>' : st.tls_addr ? '<span class="badge ok">đang chạy</span>' : "") : '<span class="badge">chưa bật</span>',
      "relay-badge": s.relay_host ? (st.relay_up ? '<span class="badge ok">đã kết nối</span>' : '<span class="badge warn">chưa kết nối</span>') : '<span class="badge">chưa bật</span>',
      "domain-state": s.domain ? `<p class="hint">${st.tls_error ? esc("Không mở được cổng: " + st.tls_error) : hasCert(s.domain) ? "Đã có chứng chỉ." : "Chứng chỉ được cấp ở lần truy cập đầu tiên."}</p>` : "",
      "relay-state": s.relay_host ? `<p class="hint">${st.relay_up ? (hasCert(s.relay_host) ? "Đã có chứng chỉ." : "Chứng chỉ được cấp ở lần truy cập đầu tiên.") : esc(st.relay_error || "Đang kết nối...")}</p>` : "",
    };
  };
  const L = live(st);
  view.innerHTML = `
    <form id="access">
      <section class="section card">
        ${head("globe", `Truy cập ${esc(s.name)}`)}
        <p class="lead">Các cách để thiết bị khác tới được ${esc(s.name)}. Trình duyệt đo các địa chỉ và chuyển sang địa chỉ nhanh hơn hẳn. Tailscale, tên miền riêng và relay đều mã hoá.</p>
        <label class="f"><span>tên máy</span><input name="name" value="${esc(s.name)}" required autocomplete="off"></label>
      </section>

      ${fold({ id: "access-addrs", icon: "pulse", tint: "green", title: `Địa chỉ của ${s.name}`, meta: `<span id="addr-count">${count(a.addrs.length)}</span>`, open: true, body: `
        <p class="hint">Kiểm tra gọi thử từng địa chỉ qua mạng thật, đi qua cả relay.</p>
        <ul class="items" id="addrs">${addrRows(a.addrs)}</ul>
        <div class="actions"><button type="button" class="btn small" id="check">${svg("pulse")}Kiểm tra</button></div>` })}

      ${fold({ id: "access-tailscale", icon: "tailscale", title: "Tailscale", meta: `<span id="ts-badge">${tsBadge(a)}</span>`, open: true, body: `<div id="ts-body">${tailscaleBody(a, s.name)}</div>` })}

      ${fold({ id: "access-advanced", icon: "tune", tint: "yellow", title: "Nâng cao",
        meta: `<span id="adv-badge">${L["adv-badge"]}</span>`,
        open: !!advancedWarn, body: `
        <div class="sub">
          <h3><span class="ico small">${svg("link")}</span><span class="grow">Tên miền riêng</span><span id="domain-badge">${L["domain-badge"]}</span></h3>
          <p class="hint">Trỏ DNS của tên miền về IP công khai của ${esc(s.name)} và mở cổng trên router. syncem tự xin chứng chỉ Let's Encrypt (TLS-ALPN-01), nên cổng 443 từ Internet phải tới được cổng HTTPS dưới đây.</p>
          <div class="cols">
            <label class="f"><span>tên miền</span><input name="domain" value="${esc(s.domain || "")}" placeholder="files.example.com" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
            <label class="f"><span>cổng HTTPS trên ${esc(s.name)}</span><input name="tls_addr" value="${esc(s.tls_addr || "")}" placeholder="443" inputmode="numeric" autocomplete="off"></label>
          </div>
          <div id="domain-state">${L["domain-state"]}</div>
        </div>
        <div class="sub">
          <h3><span class="ico small">${svg("server")}</span><span class="grow">Relay</span><span id="relay-badge">${L["relay-badge"]}</span></h3>
          <p class="hint">Khi ${esc(s.name)} không mở được cổng ra Internet. Chạy <code>syncem relay</code> trên một VPS để lấy pairing code, rồi trỏ DNS của tên miền dưới đây về IP của VPS. Relay chỉ đọc tên miền để định tuyến, chuyển tiếp TLS mà không giải mã.</p>
          <label class="f"><span>pairing code</span><input name="relay_code" value="${esc(s.relay_code || "")}" placeholder="sr1...." autocomplete="off" autocapitalize="off" spellcheck="false"></label>
          <label class="f"><span>tên miền trỏ về VPS</span><input name="relay_host" value="${esc(s.relay_host || "")}" placeholder="pc.example.com" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
          <div id="relay-state">${L["relay-state"]}</div>
        </div>
        <div class="sub">
          <h3><span class="ico small">${svg("pin")}</span><span class="grow">Địa chỉ khác</span></h3>
          <p class="hint">Những địa chỉ khác dẫn tới ${esc(s.name)}, ví dụ trong mạng LAN hoặc qua một proxy. Mỗi dòng một địa chỉ.</p>
          <label class="f"><textarea name="extra" rows="3" placeholder="http://192.168.1.10:7460" aria-label="Địa chỉ khác" spellcheck="false" autocapitalize="off">${esc((s.extra || []).join("\n"))}</textarea></label>
        </div>` })}

      <div class="savebar" hidden><p class="warn-note" id="stale" hidden>Cài đặt vừa được đổi ở nơi khác. Tải lại để xem bản mới trước khi lưu. <button type="button" class="link-btn" id="reload">Tải lại</button></p><button type="submit" class="btn primary">Lưu thay đổi</button></div>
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
      toast("Đã lưu");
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

$("#logout").title = `Đăng xuất (${D.user})`;
$("#logout").onclick = () => (location.href = "/logout");
$("#foot").textContent = `${D.node_name}${D.control ? " · máy điều khiển" : ""} · syncem ${D.version}`;
window.addEventListener("hashchange", render);
render();

function decodeBase64(b64) {
  const bin = atob(b64);
  return new TextDecoder().decode(Uint8Array.from(bin, (c) => c.charCodeAt(0)));
}
