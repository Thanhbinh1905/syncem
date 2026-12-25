"use strict";

const DATA = JSON.parse(decodeBase64(document.getElementById("index-data").innerHTML.trim()));

const $ = (s, el = document) => el.querySelector(s);
const ROOT = DATA.uri_prefix;
const SEGS = DATA.href.split("/").filter(Boolean);
const Q = new URLSearchParams(location.search).get("q") || "";
const IS_TOUCH = matchMedia("(hover: none)").matches;
const CAN_SHARE = window.isSecureContext && !!navigator.canShare;

// Resolve against the origin so a page opened as http://user:pass@host still works:
// browsers refuse fetch() on URLs that carry credentials.
const abs = (u) => location.origin + u;
const api = (u, opts) => fetch(abs(u), opts);
const enc = (segs) => segs.map(encodeURIComponent).join("/");
const DIR_SEGS = DATA.kind === "Index" ? SEGS : SEGS.slice(0, -1);
const DIR_URL = ROOT + (DIR_SEGS.length ? enc(DIR_SEGS) + "/" : "");
const urlOf = (p) => DIR_URL + enc(p.name.split("/")) + (isDir(p) ? "/" : "");
const isDir = (p) => p.path_type.endsWith("Dir");

// Hand-drawn strokes: slightly uneven lines to match the notebook look.
const ICON = {
  dir: '<path d="M3.2 7.4c0-1.3.6-2.2 1.9-2.3l4-.1 2 2.1 7.6-.2c1.3 0 2 .8 2.1 2l-.2 8.3c0 1.3-.8 2.1-2.1 2.1H5.2c-1.2 0-2-.8-2-2.1z"/>',
  img: '<path d="M3.4 5.2c5.8-.5 11.5-.4 17.3.1.4 4.6.3 9.2-.1 13.7-5.7.5-11.4.4-17-.1-.5-4.6-.5-9.2-.2-13.7z"/><path d="M8.6 8.4c1.1 0 1.8.8 1.8 1.7 0 1-.8 1.8-1.8 1.7-.9 0-1.7-.8-1.6-1.8 0-.9.7-1.6 1.6-1.6zM20.4 15.2l-4.6-4.4-8.6 8.1"/>',
  vid: '<path d="M3.3 6.1c4.2-.4 8.5-.4 12.7 0 .4 4 .3 8-.1 11.9-4.2.4-8.4.4-12.6 0-.4-4-.4-8-0-11.9zM16.3 10.2l4.4-2.3.1 8.3-4.4-2.2"/>',
  aud: '<path d="M9.2 17.8c-.2-3.9-.1-7.8.1-11.7l10.8-2c.3 3.9.2 7.8-.1 11.7"/><path d="M6.1 15.2c1.6 0 2.9 1.2 2.9 2.7 0 1.6-1.3 2.8-2.9 2.8-1.6 0-2.8-1.2-2.8-2.8 0-1.5 1.2-2.7 2.8-2.7zM17.1 13.1c1.6 0 2.9 1.2 2.9 2.7 0 1.6-1.3 2.8-2.9 2.8-1.6 0-2.8-1.2-2.8-2.8 0-1.5 1.2-2.7 2.8-2.7z"/>',
  zip: '<path d="M6.2 3.2c3-.2 6-.2 9 0l3.9 4c.2 4.6.2 9.2 0 13.7-4.3.2-8.6.2-12.9 0-.3-5.9-.3-11.8 0-17.7z"/><path d="M11 3.3v2.1m.1 1.8v2.2m-.1 1.9v2.1m-1.1 1.4h2.3l.1 3.1h-2.4z"/>',
  doc: '<path d="M6.2 3.2c3-.2 6-.2 9 0l3.9 4c.2 4.6.2 9.2 0 13.7-4.3.2-8.6.2-12.9 0-.3-5.9-.3-11.8 0-17.7z"/><path d="M9.1 12.1c2.3-.1 4.6-.1 6.9.1M9 16c2.4-.1 4.7-.1 7 0M9.1 8.2c1-.1 2-.1 3 0"/>',
  file: '<path d="M6.2 3.2c3-.2 6-.2 9 0l3.9 4c.2 4.6.2 9.2 0 13.7-4.3.2-8.6.2-12.9 0-.3-5.9-.3-11.8 0-17.7z"/><path d="M15.1 3.4c-.1 1.3-.1 2.5.1 3.8 1.3.1 2.6.1 3.8 0"/>',
  more: '<path d="M12 4.3c.6 0 1 .4 1 1s-.5 1-1 1-1-.5-1-1 .4-1 1-1zM12 11c.6 0 1 .4 1 1s-.5 1-1 1-1-.5-1-1 .4-1 1-1zM12 17.7c.6 0 1 .4 1 1s-.5 1-1 1-1-.5-1-1 .4-1 1-1z"/>',
  download: '<path d="M12.2 3.8c-.2 3.6-.1 7.3.1 10.9M7.6 10.6l4.6 4.6 4.4-4.7M4.6 19.6c4.9.4 9.8.4 14.7-.1"/>',
  share: '<path d="M12.1 15c-.2-3.9-.1-7.8.1-11.7M8 7.2l4.1-4 4.1 4.1M5.2 11.8c-.2 2.5-.2 5 .1 7.5 1 1.5 2.4 1.6 4 1.7 2.5.1 5 .1 7.4-.2 1.3-.2 2-1 2.1-2.4.2-2.2.1-4.4-.1-6.6"/>',
  eye: '<path d="M2.4 12.2C5 7.6 8.3 5.5 12 5.4s7.2 2.2 9.6 6.6c-2.5 4.6-5.8 6.7-9.6 6.7S5 16.6 2.4 12.2z"/><path d="M12.1 9.2c1.6 0 2.9 1.3 2.8 2.9 0 1.6-1.4 2.8-3 2.8-1.5-.1-2.7-1.3-2.7-2.9.1-1.5 1.3-2.8 2.9-2.8z"/>',
  rename: '<path d="M4.1 19.9c1.3.1 2.6 0 3.9-.1L19.2 8.9l-4.1-4.2L4.2 15.9c-.2 1.3-.2 2.7-.1 4z"/><path d="M13.4 6.5l4.1 4.1"/>',
  trash: '<path d="M4.2 7.1c5.2-.3 10.4-.3 15.6.1M10.1 11.1c-.1 2-.1 4 .1 6M14 11c.1 2 .1 4 0 6.1M6.1 7.3c.2 4.3.6 8.6 1.1 12.8 3.2.3 6.4.3 9.6 0 .5-4.2.9-8.5 1.1-12.8M9.1 7c-.1-1-.1-1.9 0-2.9 1.9-.2 3.9-.2 5.8.1.1.9.1 1.9 0 2.8"/>',
  open: '<path d="M9.2 5.8c2.1 2 4.1 4.1 6 6.3-2 2-4 4-6.1 5.9"/>',
  close: '<path d="M6.2 6.1c4 3.8 7.8 7.8 11.7 11.8M17.9 6.2C13.9 10 10 14 6.1 17.9"/>',
  copy: '<path d="M8.2 8.3c3.7-.3 7.4-.3 11.1 0 .3 3.7.3 7.4 0 11.1-3.7.3-7.4.3-11.1 0-.3-3.7-.3-7.4 0-11.1z"/><path d="M15.6 5.2c0-.5 0-1 .1-1.4-3.7-.3-7.4-.3-11.1 0-.3 3.7-.3 7.4 0 11.1l1.4.1"/>',
  monitor: '<path d="M3.6 5.2c5.6-.4 11.2-.4 16.8 0 .3 3.4.3 6.8 0 10.2-5.6.4-11.2.4-16.8 0-.3-3.4-.3-6.8 0-10.2zM8.2 19.3c2.6-.2 5.1-.2 7.7 0M12 15.6v3.6"/>',
  term: '<path d="M3.8 5.3c5.5-.3 11-.3 16.5 0 .3 4.5.3 9 0 13.4-5.5.3-11 .3-16.5 0-.3-4.4-.3-8.9 0-13.4zM7.4 9.6l3 2.5-3 2.6M12.6 15c1.4-.1 2.8-.1 4.2 0"/>',
  link: '<path d="M10.3 13.7c1.4 1.5 3.4 1.6 4.9.2l3-3c1.4-1.5 1.4-3.5 0-4.9s-3.5-1.4-4.9 0l-1.2 1.2M13.7 10.3c-1.4-1.5-3.4-1.6-4.9-.2l-3 3c-1.4 1.5-1.4 3.5 0 4.9s3.5 1.4 4.9 0l1.2-1.2"/>',
};
const svg = (name) => `<svg viewBox="0 0 24 24" data-icon="${name}" aria-hidden="true">${ICON[name]}</svg>`;

const EXT = {
  img: "jpg jpeg png gif webp avif bmp svg heic heif ico",
  vid: "mp4 mov m4v webm mkv avi",
  aud: "mp3 m4a aac wav flac ogg opus",
  zip: "zip rar 7z tar gz tgz bz2 xz zst",
  doc: "pdf doc docx xls xlsx ppt pptx txt md csv json odt rtf epub",
};
function kindOf(p) {
  if (isDir(p)) return "dir";
  const ext = p.name.split(".").pop().toLowerCase();
  for (const k in EXT) if (EXT[k].split(" ").includes(ext)) return k;
  return "file";
}
const PREVIEW_IMG_MAX = 25 * 1024 * 1024;
const isPreviewable = (p) => {
  const k = kindOf(p);
  return k === "img" || (k === "vid" && /\.(mp4|mov|m4v|webm)$/i.test(p.name));
};
const isHTML = (p) => !isDir(p) && /\.html?$/i.test(p.name);
const opensInViewer = (p) => isPreviewable(p) || isHTML(p);

/* ---------- formatting ---------- */
function fmtSize(n) {
  if (n < 1024) return n + " B";
  const u = ["KB", "MB", "GB", "TB"];
  let i = -1;
  do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
  return (n < 10 ? n.toFixed(1) : Math.round(n)) + " " + u[i];
}
const rtf = new Intl.RelativeTimeFormat(document.documentElement.lang === "en" ? "en" : "vi", { numeric: "auto" });
function fmtTime(ms) {
  const s = (Date.now() - ms) / 1000;
  if (s < 45) return i18n("ui.just-now");
  if (s < 3600) return rtf.format(-Math.round(s / 60), "minute");
  if (s < 86400) return rtf.format(-Math.round(s / 3600), "hour");
  if (s < 7 * 86400) return rtf.format(-Math.round(s / 86400), "day");
  return new Date(ms).toLocaleDateString(document.documentElement.lang === "en" ? "en-US" : "vi-VN");
}
const esc = (s) => s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const metaOf = (p) => (isDir(p) ? i18nCount("ui.itemCount", p.size) : fmtSize(p.size)) + " · " + fmtTime(p.mtime);

/* ---------- toast ---------- */
let toastTimer;
function toast(msg, error = false) {
  const t = $(".toast");
  t.textContent = msg;
  t.classList.toggle("error", error);
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.hidden = true), error ? 4500 : 2500);
}

async function ok(res) {
  if (res.status === 401) {
    location.href = abs("/login?next=" + encodeURIComponent(location.pathname + location.search));
    throw new Error(i18n("ui.session.expired"));
  }
  if (res.status >= 400) {
    const text = await res.text().catch(() => "");
    throw new Error(`${res.status} ${text || res.statusText}`.trim());
  }
  return res;
}

/* ---------- header / breadcrumbs ---------- */
function renderCrumbs() {
  const nav = $(".crumbs");
  const home = document.documentElement.lang === "en" ? i18n("ui.home") : i18n("ui.home.page");
  const parts = [SEGS.length ? `<a class="tab" href="${ROOT}">${home}</a>` : `<span class="tab current" aria-current="page">${home}</span>`];
  // Deep folders keep the pinned path short: Home, "…", the parent and the folder.
  const from = SEGS.length > 3 ? SEGS.length - 2 : 0;
  if (from) {
    const hidden = SEGS.slice(0, from);
    parts.push(`<a class="tab" href="${ROOT + enc(hidden)}/" title="${esc(hidden.join(" / "))}" aria-label="${esc(hidden.join(" / "))}">…</a>`);
  }
  SEGS.forEach((seg, i) => {
    if (i < from) return;
    if (i === SEGS.length - 1) parts.push(`<span class="tab current" aria-current="page">${esc(seg)}</span>`);
    else parts.push(`<a class="tab" href="${ROOT + enc(SEGS.slice(0, i + 1))}/">${esc(seg)}</a>`);
  });
  nav.innerHTML = parts.join("");
  document.title = (SEGS.at(-1) || home) + " · syncem";
}

function setupHeader() {
  const form = $(".search");
  if (!DATA.allow_search || DATA.kind !== "Index") form.hidden = true;
  form.q.value = Q;
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const q = form.q.value.trim();
    location.href = DIR_URL + (q ? "?q=" + encodeURIComponent(q) : "");
  });
  if (DATA.user) {
    const btn = $("#logout");
    btn.hidden = false;
    btn.title = `${i18n("ui.sign-out")} (${DATA.user})`;
    btn.onclick = () => SyncemPaths.signOut().catch((err) => toast(i18n("ui.could-not-sign-out") + err.message, true));
  }
}

let NODES = [];
const busyNow = () => active > 0 || !$(".editor").hidden || !!pageOpen;

async function setupNodes() {
  let data;
  try {
    const r = await api("/api/nodes", { cache: "no-store" });
    if (!r.ok) return;
    data = await r.json();
  } catch {
    return;
  }
  NODES = data.nodes;
  const self = NODES.find((n) => n.self);
  if (!self) {
    if (DATA.elsewhere) goElsewhere();
    return;
  }
  const chip = $("#node");
  $(".node-name", chip).textContent = self.name;
  chip.title = i18n("ui.viewing") + self.name;
  if (NODES.length > 1) {
    chip.hidden = false;
    chip.onclick = openNodes;
  }
  measureRoute(self);
  // Addresses change (Tailscale Serve turned on, a new domain): reload them before measuring again.
  const again = async () => {
    try {
      const r = await api("/api/nodes", { cache: "no-store" });
      if (r.ok) NODES = (await r.json()).nodes;
    } catch {}
    const now = NODES.find((n) => n.self);
    if (now) measureRoute(now);
  };
  setInterval(again, 5 * 60 * 1000);
  addEventListener("online", again);
  document.addEventListener("visibilitychange", () => document.visibilityState === "visible" && again());
}

let measuring = false;
async function measureRoute(self) {
  if (measuring) return;
  measuring = true;
  try {
    const here = self.addrs.find((a) => a.url === location.origin) || { url: location.origin, kind: "current" };
    const addrs = self.addrs.some((a) => a.url === location.origin) ? self.addrs : [here, ...self.addrs];
    const live = await SyncemPaths.measure(addrs, self.id);
    const cur = live.find((a) => a.url === location.origin);
    const route = $("#route");
    if (cur) {
      route.innerHTML = `${i18n("ui.via")}<b>${esc(here.kind === "current" ? location.host : SyncemPaths.label(here.kind))}</b> · ${cur.ms || "<1"} ms`;
      route.hidden = false;
    }
    const fast = live[0];
    const secureOK = location.protocol !== "https:" || fast?.url.startsWith("https:");
    if (fast && fast.url !== location.origin && secureOK && !busyNow() && (!cur || (fast.ms < cur.ms * 0.6 && cur.ms - fast.ms > 25))) {
      toast(`${i18n("ui.switching-to")}${SyncemPaths.label(fast.kind)}${i18n("ui.to-get-there-faster")}`);
      SyncemPaths.handoff(fast.url, location.pathname + location.search);
    }
  } finally {
    measuring = false;
  }
}

// This machine shares nothing with the user: go to the one they can see, or let them pick.
async function goElsewhere() {
  if (NODES.length === 0) {
    $(".empty-sub").textContent = i18n("ui.no-folders-have-been-shared-with-you-ask-an-admin-to-g");
    return;
  }
  if (NODES.length > 1) return openNodes();
  const fast = await SyncemPaths.reach(NODES[0].addrs, NODES[0].id);
  if (fast) return SyncemPaths.handoff(fast.url, "/");
  $(".empty-sub").textContent = `${i18n("ui.can-t-reach")}${NODES[0].name}${i18n("ui.from-this-device")}`;
}

// nodeState sums up a device from the control's view and this browser's checks of its addresses.
function nodeState(n, states) {
  if (n.self) return { tone: "on", text: i18n("ui.viewing.status") };
  const fast = SyncemPaths.fastest(states);
  if (fast) return { tone: "on", text: i18n("paths.via", { kind: SyncemPaths.label(fast.kind), ms: fast.ms }) };
  if (states.some((s) => s.status === "checking")) return { tone: "wait", text: i18n("paths.checking") };
  if (n.online === false) return { tone: "", text: i18n("paths.offline") };
  return { tone: "warn", text: i18n("paths.noReachable"), hint: i18n("paths.noReachableHint") };
}

function openNodes() {
  const watches = [];
  const sheet = openSheet(`
    <div class="sheet-head"><div class="name">${i18n("manage.nodes.chooseDevice")}</div></div>
    <div class="tiles live">${NODES.map((n, i) => `
      <button type="button" class="tile" data-i="${i}"${n.self ? ' aria-current="true"' : ""}>
        <span class="ico${n.control ? " yellow" : ""}">${svg("monitor")}</span>
        <span class="tile-t"><span class="hl">${esc(n.name)}</span></span>
        <span class="tile-s" aria-live="polite"></span>
      </button>`).join("")}
    </div>`, () => watches.forEach((w) => w?.stop()));
  const show = (i, states) => {
    const st = nodeState(NODES[i], states);
    $(`[data-i="${i}"] .tile-s`, sheet).innerHTML =
      `<span class="node-dot ${st.tone}"></span>${esc(st.text)}${st.hint ? `<span class="tile-h">${esc(st.hint)}</span>` : ""}`;
  };
  const check = (i) => {
    watches[i]?.stop();
    watches[i] = SyncemPaths.watch(NODES[i].addrs, NODES[i].id, (states) => show(i, states));
    show(i, watches[i].states);
  };
  NODES.forEach((n, i) => (n.self ? show(i, []) : check(i)));
  sheet.querySelectorAll("[data-i]").forEach((b) => (b.onclick = async () => {
    const i = +b.dataset.i;
    if (NODES[i].self) return closeSheet();
    const fast = SyncemPaths.fastest(watches[i].states) || (await watches[i].first);
    if (fast) return SyncemPaths.handoff(fast.url, "/");
    if (sheet.contains(b)) check(i);
  }));
}

/* ---------- file list ---------- */
let sortKey = localStorage.getItem("syncem.sort") || "mtime";
const collator = new Intl.Collator("vi", { numeric: true, sensitivity: "base" });

function sorted(paths) {
  return [...paths].sort((a, b) => {
    const d = isDir(b) - isDir(a);
    if (d) return d;
    if (sortKey === "name") return collator.compare(a.name, b.name);
    if (sortKey === "size") return b.size - a.size;
    return b.mtime - a.mtime;
  });
}

function thumbHtml(p, url) {
  const k = kindOf(p);
  if (k === "img" && p.size <= PREVIEW_IMG_MAX) {
    return `<span class="thumb img"><img loading="lazy" decoding="async" src="${url}" alt=""></span>`;
  }
  return `<span class="thumb ${k}">${svg(k)}</span>`;
}

let VIEW = [];
function renderList() {
  const list = $(".files");
  VIEW = sorted(DATA.paths || []);
  list.innerHTML = VIEW.map((p, i) => {
    const url = urlOf(p);
    const dir = isDir(p);
    const attrs = dir ? "" : opensInViewer(p) ? 'data-preview' : "download";
    return `<li class="row" data-i="${i}">
      <a class="row-main" href="${url}" ${attrs}>
        ${thumbHtml(p, url)}
        <span class="info"><div class="name"><span class="hl">${esc(p.name)}</span></div><div class="meta">${metaOf(p)}</div></span>
      </a>
      <span class="row-actions">
        ${dir ? "" : `<a class="icon-btn dl" href="${url}" download title="${i18n("ui.download")}">${svg("download")}</a>`}
        <button class="icon-btn more" title="${i18n("ui.more")}">${svg("more")}</button>
      </span>
    </li>`;
  }).join("");

  const files = VIEW.filter((p) => !isDir(p));
  const total = files.reduce((s, p) => s + p.size, 0);
  const summary = $(".summary");
  if (Q) summary.innerHTML = `<b>${VIEW.length}</b> ${i18n("ui.results-for")}<span class="query">“${esc(Q)}”</span>`;
  else summary.innerHTML = VIEW.length ? `${i18nCount("ui.itemCount", VIEW.length, { count: `<b>${VIEW.length}</b>` })}${files.length ? ` · <b>${fmtSize(total)}</b>` : ""}` : "";

  const empty = $(".empty");
  empty.hidden = VIEW.length > 0;
  if (!VIEW.length) {
    if (Q) {
      $(".empty-title").textContent = i18n("ui.not-found");
      $(".empty-sub").textContent = `${i18n("ui.no-files-match")}${Q}”`;
    } else {
      $(".empty-title").textContent = DATA.elsewhere ? i18n("ui.this-device-has-not-shared-anything-with-you") : DATA.dir_exists ? i18n("ui.folder-is-empty") : i18n("ui.folder-does-not-exist");
      $(".empty-sub").textContent = DATA.elsewhere ? i18n("ui.finding-devices-shared-with-you") : !DATA.allow_upload ? "" : IS_TOUCH
        ? i18n("ui.click-upload-to-choose-photos-or-files")
        : i18n("ui.drop-files-or-folders-here-paste-ctrl-v-or-click-uploa");
    }
  }
}

async function refresh() {
  const qs = "?json" + (Q ? "&q=" + encodeURIComponent(Q) : "");
  try {
    const res = await ok(await api(DIR_URL + qs, { cache: "no-store" }));
    const data = await res.json();
    DATA.paths = data.paths;
    DATA.dir_exists = data.dir_exists;
    renderList();
  } catch (err) {
    toast(i18n("ui.could-not-load-file-list") + err.message, true);
  }
}

function setupList() {
  const sel = $("#sort");
  sel.value = sortKey;
  sel.onchange = () => {
    sortKey = sel.value;
    localStorage.setItem("syncem.sort", sortKey);
    renderList();
  };
  if (DATA.allow_archive && !Q) {
    const zip = $("#zip");
    zip.hidden = false;
    zip.href = DIR_URL + "?zip";
  }
  $(".files").addEventListener("click", (e) => {
    const row = e.target.closest(".row");
    if (!row) return;
    const p = VIEW[+row.dataset.i];
    if (e.target.closest(".more")) {
      e.preventDefault();
      openActions(p);
    } else if (e.target.closest("[data-preview]")) {
      e.preventDefault();
      openViewer(p);
    }
  });
  renderList();
}

/* ---------- sheet (action menu + dialogs) ---------- */
let sheetClose = null;
function openSheet(html, onClose) {
  const sheet = $(".sheet");
  const back = $(".sheet-backdrop");
  sheet.innerHTML = html;
  sheet.hidden = back.hidden = false;
  sheetClose = () => {
    sheet.hidden = back.hidden = true;
    sheet.innerHTML = "";
    sheetClose = null;
    onClose?.();
  };
  back.onclick = () => sheetClose?.();
  return sheet;
}
const closeSheet = () => sheetClose?.();

function dialog({ title, desc = "", input = null, confirm = "OK", danger = false }) {
  return new Promise((resolve) => {
    let result = null;
    const sheet = openSheet(`
      <h3>${esc(title)}</h3>
      ${desc ? `<p class="desc">${esc(desc)}</p>` : ""}
      <form>
        ${input !== null ? `<input class="field" name="v" value="${esc(input)}" autocomplete="off" autocapitalize="off" spellcheck="false">` : ""}
        <div class="sheet-buttons">
          <button type="button" class="btn ghost" data-cancel>${i18n("ui.cancel.button")}</button>
          <button type="submit" class="btn ${danger ? "danger" : "primary"}">${esc(confirm)}</button>
        </div>
      </form>`, () => resolve(result));
    const form = $("form", sheet);
    $("[data-cancel]", sheet).onclick = closeSheet;
    form.onsubmit = (e) => {
      e.preventDefault();
      result = input !== null ? form.v.value.trim() : true;
      if (input !== null && !result) return;
      closeSheet();
    };
    const field = form.v;
    if (field) {
      field.focus();
      const dot = field.value.lastIndexOf(".");
      field.setSelectionRange(0, dot > 0 ? dot : field.value.length);
    }
  });
}

function openActions(p) {
  const url = urlOf(p);
  const dir = isDir(p);
  const canMove = DATA.allow_upload && DATA.allow_delete && !Q;
  const items = [];
  if (dir) {
    items.push(`<a class="sheet-item" href="${url}">${svg("open")}<span class="hl">${i18n("ui.open")}</span></a>`);
    if (DATA.allow_archive) items.push(`<a class="sheet-item" href="${url}?zip" download>${svg("download")}<span class="hl">${i18n("ui.download-zip")}</span></a>`);
  } else {
    items.push(`<a class="sheet-item" href="${url}" download>${svg("download")}<span class="hl">${i18n("ui.download")}</span></a>`);
    if (CAN_SHARE) items.push(`<button class="sheet-item" data-act="share">${svg("share")}<span class="hl">${i18n("ui.share-save-to-photos-or-files")}</span></button>`);
    if (opensInViewer(p)) items.push(`<button class="sheet-item" data-act="view">${svg("eye")}<span class="hl">${i18n("ui.view")}</span></button>`);
    if (isHTML(p)) items.push(`<a class="sheet-item" href="${url}?view" target="_blank">${svg("term")}<span class="hl">${i18n("ui.view-source")}</span></a>`);
    else if (!isPreviewable(p)) items.push(`<a class="sheet-item" href="${url}?view" target="_blank">${svg("eye")}<span class="hl">${i18n("ui.view")}</span></a>`);
  }
  if (p.link) items.push(`<button class="sheet-item" data-act="link">${svg("link")}<span class="hl">${i18n("links.create.action")}</span></button>`);
  if (canMove) items.push(`<button class="sheet-item" data-act="rename">${svg("rename")}<span class="hl">${i18n("ui.rename-move")}</span></button>`);
  if (DATA.allow_delete) items.push(`<button class="sheet-item danger" data-act="delete">${svg("trash")}<span class="hl">${i18n("ui.delete.action")}</span></button>`);

  const sheet = openSheet(`
    <div class="sheet-head">${thumbHtml(p, url)}<div class="info"><div class="name">${esc(p.name)}</div><div class="meta">${metaOf(p)}</div></div></div>
    ${items.join("")}`);
  sheet.addEventListener("click", async (e) => {
    const a = e.target.closest(".sheet-item");
    if (!a) return;
    const act = a.dataset.act;
    if (!act) return setTimeout(closeSheet, 50);
    if (act === "share") return shareFile(p);
    if (act === "link") return linkSheet(p);
    closeSheet();
    if (act === "view") openViewer(p);
    else if (act === "rename") renamePath(p);
    else if (act === "delete") deletePath(p);
  });
}

/* ---------- public links ---------- */
const EXPIRIES = { "1h": "hour", "1d": "day", "7d": "week", "30d": "month", never: "never" };

async function linkSheet(p) {
  let pub = true;
  try {
    pub = (await (await ok(await api("/api/links", { cache: "no-store" }))).json()).public.length > 0;
  } catch {
    // Creating reports the same problem if the check could not run.
  }
  if (!pub) return noPublicAddress();
  const sheet = openSheet(`
    <h3>${i18n("links.create.title")}</h3>
    <p class="desc">${esc(p.name)}</p>
    <form class="link-form">
      <label class="lf"><span>${i18n("links.create.expires")}</span>
        <select name="expires">${Object.entries(EXPIRIES).map(([e, k]) => `<option value="${e}"${e === "7d" ? " selected" : ""}>${i18n("links.expiry." + k)}</option>`).join("")}</select></label>
      <label class="lf"><span>${i18n("links.create.limit")}</span>
        <input name="limit" type="number" min="1" step="1" inputmode="numeric" placeholder="${i18n("links.create.noLimit")}"></label>
      <label class="lf"><span>${i18n("links.create.password")}</span>
        <input name="password" type="password" autocomplete="new-password" placeholder="${i18n("links.create.noPassword")}"></label>
      <div class="sheet-buttons">
        <button type="button" class="btn ghost" data-cancel>${i18n("ui.cancel.button")}</button>
        <button type="submit" class="btn primary">${i18n("links.create.submit")}</button>
      </div>
    </form>`);
  const form = $("form", sheet);
  $("[data-cancel]", sheet).onclick = closeSheet;
  form.onsubmit = async (e) => {
    e.preventDefault();
    const btn = $("[type=submit]", form);
    btn.disabled = true;
    try {
      const res = await api("/api/links", {
        method: "POST",
        headers: { "X-Syncem": "1", "Content-Type": "application/json" },
        body: JSON.stringify({ path: "/" + [...DIR_SEGS, p.name].join("/"), expires: form.expires.value, limit: +form.limit.value || 0, password: form.password.value }),
      });
      if (res.status === 409) return noPublicAddress();
      if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || res.statusText);
      linkReady(p, (await res.json()).url);
    } catch (err) {
      btn.disabled = false;
      toast(i18n("links.create.failed") + err.message, true);
    }
  };
}

function linkReady(p, url) {
  const sheet = openSheet(`
    <h3>${i18n("links.ready.title")}</h3>
    <p class="desc">${i18n(isDir(p) ? "links.ready.folder" : "links.ready.file", { name: p.name })}</p>
    <div class="link-out">
      <div class="link-url" aria-label="${i18n("links.ready.title")}">${esc(url).replaceAll("/", "/<wbr>")}</div>
      <button type="button" class="btn" data-copy>${svg("copy")}${i18n("links.ready.copy")}</button>
    </div>
    <div class="sheet-buttons">
      ${navigator.share ? `<button type="button" class="btn ghost" data-send>${svg("share")}${i18n("links.ready.send")}</button>` : ""}
      <button type="button" class="btn primary" data-done>${i18n("links.ready.done")}</button>
    </div>`);
  $("[data-copy]", sheet).onclick = () => copyText(url);
  $("[data-done]", sheet).onclick = closeSheet;
  const send = $("[data-send]", sheet);
  if (send) send.onclick = () => navigator.share({ url }).catch(() => {});
}

function noPublicAddress() {
  const sheet = openSheet(`
    <h3>${i18n("links.create.title")}</h3>
    <p class="desc">${i18n("links.noPublicAddress")} ${DATA.admin ? i18n("links.noPublicAddress.admin") : i18n("links.askAdmin")}</p>
    <div class="sheet-buttons">
      <button type="button" class="btn ghost" data-cancel>${i18n("ui.cancel.button")}</button>
      ${DATA.admin ? `<a class="btn primary" href="${abs("/__syncem/manage#access-relay")}">${i18n("links.setUpAccess.short")}</a>` : ""}
    </div>`);
  $("[data-cancel]", sheet).onclick = closeSheet;
}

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

const shareCache = new Map();
async function shareFile(p) {
  const url = urlOf(p);
  try {
    let file = shareCache.get(url);
    if (!file) {
      toast(i18n("ui.preparing-file"));
      const blob = await (await ok(await api(url))).blob();
      file = new File([blob], p.name.split("/").pop(), { type: blob.type });
      shareCache.set(url, file);
    }
    if (!navigator.canShare({ files: [file] })) throw new Error(i18n("ui.this-browser-can-t-share-this-file"));
    await navigator.share({ files: [file] });
    closeSheet();
  } catch (err) {
    if (err.name === "AbortError") return;
    // iOS drops the tap gesture while the file downloads; the second tap shares from cache.
    if (err.name === "NotAllowedError") toast(i18n("ui.the-file-is-ready-click-share-again"));
    else toast(i18n("ui.share-failed") + err.message, true);
  }
}

async function renamePath(p) {
  const name = await dialog({ title: i18n("ui.rename-move"), desc: i18n("ui.folder.path.example") + p.name, input: p.name, confirm: i18n("ui.save") });
  if (!name || name === p.name) return;
  const segs = (DIR_SEGS.join("/") + "/" + name).split("/").filter(Boolean);
  if (segs.some((s) => s === "." || s === "..")) return toast(i18n("ui.invalid-name"), true);
  const dest = ROOT + enc(segs) + (isDir(p) ? "/" : "");
  try {
    const head = await api(dest, { method: "HEAD" });
    if (head.status !== 404) throw new Error(i18n("ui.nameExists", { 0: name }));
    await ok(await api(urlOf(p), { method: "MOVE", headers: { Destination: location.origin + dest } }));
    toast(i18n("ui.renamed"));
    refresh();
  } catch (err) {
    toast(i18n("ui.could-not-rename") + err.message, true);
  }
}

async function deletePath(p) {
  const yes = await dialog({
    title: i18n("ui.delete.confirmShort"),
    desc: isDir(p) ? `${i18n("ui.delete-folder")}${p.name}”${i18n("ui.and-all-its-contents")}` : `${i18n("ui.delete.confirm")}${p.name}”.`,
    confirm: i18n("ui.delete.action"),
    danger: true,
  });
  if (!yes) return;
  try {
    await ok(await api(urlOf(p), { method: "DELETE" }));
    toast(i18n("ui.deleted.status"));
    refresh();
  } catch (err) {
    toast(i18n("ui.could-not-delete") + err.message, true);
  }
}

async function newFolder() {
  const name = await dialog({ title: i18n("ui.new-folder"), input: "", confirm: i18n("ui.create") });
  if (!name) return;
  if (/(^|\/)\.\.?(\/|$)/.test(name)) return toast(i18n("ui.invalid-name"), true);
  try {
    await ok(await api(DIR_URL + enc(name.split("/").filter(Boolean)), { method: "MKCOL" }));
    toast(i18n("ui.folder-created"));
    refresh();
  } catch (err) {
    toast(i18n("ui.could-not-create") + err.message, true);
  }
}

/* ---------- media viewer ---------- */
let viewerIndex = -1;
function openViewer(p) {
  if (isHTML(p)) return openPage(p);
  const media = VIEW.filter(isPreviewable);
  viewerIndex = media.indexOf(p);
  showViewer(media);
}
function showViewer(media) {
  const p = media[viewerIndex];
  const url = urlOf(p);
  const v = $(".viewer");
  const media_ = kindOf(p) === "img"
    ? `<img src="${url}" alt="${esc(p.name)}">`
    : `<video src="${url}" controls playsinline autoplay></video>`;
  const body = `<figure class="polaroid">${media_}<figcaption>${esc(p.name.split("/").pop())}</figcaption></figure>`;
  v.innerHTML = `
    <div class="viewer-bar">
      <button class="icon-btn" data-close title="${i18n("ui.close")}">${svg("close")}</button>
      <div class="title">${esc(p.name)} <span class="of">· ${viewerIndex + 1}/${media.length}</span></div>
      ${CAN_SHARE ? `<button class="icon-btn" data-share title="${i18n("ui.share")}">${svg("share")}</button>` : ""}
      <a class="icon-btn" href="${url}" download title="${i18n("ui.download")}">${svg("download")}</a>
    </div>
    <div class="viewer-body">${body}</div>
    ${IS_TOUCH && kindOf(p) === "img" ? `<div class="viewer-hint">${CAN_SHARE ? i18n("ui.tap-share-or-hold-the-image-to-save-it-to-photos") : i18n("ui.hold-the-image-to-save-it-to-photos")}</div>` : ""}`;
  v.hidden = false;
  $("[data-close]", v).onclick = closeViewer;
  const share = $("[data-share]", v);
  if (share) share.onclick = () => shareFile(p);
  $(".viewer-body", v).onclick = (e) => { if (e.target.classList.contains("viewer-body")) closeViewer(); };
  v._media = media;
}
function closeViewer() {
  if (pageOpen) return closePage();
  const v = $(".viewer");
  v.hidden = true;
  v.innerHTML = "";
}
function stepViewer(d) {
  const v = $(".viewer");
  if (v.hidden || pageOpen || !v._media) return;
  const n = v._media.length;
  if (n < 2) return;
  viewerIndex = (viewerIndex + d + n) % n;
  showViewer(v._media);
}
(() => {
  let x0 = null;
  const v = $(".viewer");
  v.addEventListener("touchstart", (e) => (x0 = e.touches.length === 1 ? e.touches[0].clientX : null), { passive: true });
  v.addEventListener("touchend", (e) => {
    if (x0 === null) return;
    const dx = e.changedTouches[0].clientX - x0;
    if (Math.abs(dx) > 60) stepViewer(dx < 0 ? 1 : -1);
    x0 = null;
  });
})();

/* ---------- HTML page viewer ---------- */
let pageOpen = null;
function openPage(p) {
  history.pushState({ page: p.name, opened: Date.now() }, "");
  showPage(p);
}

function showPage(p) {
  const url = urlOf(p);
  const v = $(".viewer");
  const note = (name, html) => `<p class="page-note" data-note="${name}" role="status" hidden>${html}</p>`;
  v.innerHTML = `
    <div class="viewer-bar">
      <button class="icon-btn" data-close title="${i18n("ui.close")}" aria-label="${i18n("ui.close")}">${svg("close")}</button>
      <div class="title" title="${esc(p.name)}">${esc(p.name)}</div>
      ${CAN_SHARE ? `<button class="icon-btn" data-share title="${i18n("ui.share")}" aria-label="${i18n("ui.share")}">${svg("share")}</button>` : ""}
      <a class="icon-btn" href="${url}" download title="${i18n("ui.download")}" aria-label="${i18n("ui.download")}">${svg("download")}</a>
      <p class="viewer-warning">${i18n("share.view.warning")}</p>
      ${note("no-scripts", i18n("share.view.noScripts"))}
      ${note("missing", i18n("share.view.missing"))}
      ${note("other-file", i18n("share.view.otherFile"))}
      ${note("link", `${i18n("share.view.link")} <a target="_blank" rel="noopener noreferrer">${i18n("share.open")} <b></b></a>`)}
    </div>
    <div class="viewer-body"></div>`;
  v.className = "viewer page-viewer";
  v.role = "dialog";
  v.ariaModal = "true";
  v.ariaLabel = p.name;
  v.hidden = false;
  pageOpen = p;
  setBehindInert(true);
  $("[data-close]", v).onclick = closePage;
  $("[data-close]", v).focus();
  const share = $("[data-share]", v);
  if (share) share.onclick = () => shareFile(p);
  loadPage(p);
}

async function loadPage(p) {
  const url = urlOf(p);
  const body = $(".viewer-body");
  body.innerHTML = `<p class="page-status" data-note="loading" role="status">${i18n("ui.loading")}</p>`;
  let status = 0;
  try {
    // A frame does not tell this page why it failed to load, so ask first.
    const res = await api(url, { method: "HEAD", cache: "no-store" });
    status = res.status;
    await ok(res);
  } catch {
    if (status === 401 || pageOpen !== p) return;
    body.innerHTML = `
      <div class="page-status" role="alert">
        <p>${i18n(status === 404 ? "ui.page.gone" : "ui.page.failed")}</p>
        <button type="button" class="btn">${i18n(status === 404 ? "ui.close" : "ui.page.retry")}</button>
      </div>`;
    $("button", body).onclick = status === 404 ? closePage : () => loadPage(p);
    if (status === 404) refresh();
    return;
  }
  if (pageOpen !== p) return;
  const frame = document.createElement("iframe");
  frame.className = "share-frame";
  frame.sandbox = "allow-scripts allow-popups allow-popups-to-escape-sandbox";
  frame.title = p.name;
  frame.src = url + "?frame";
  body.append(frame);
}

function setBehindInert(on) {
  for (const el of document.body.children) if (!el.matches(".viewer, .toast")) el.inert = on;
}

function closePage() {
  hidePage();
  // Without scripts, a link within the page adds an entry that names it too, so
  // going back once can end on another one. Closed pages must not open again.
  sessionStorage.setItem("syncem.pageClosed", Date.now());
  if (history.state?.page) history.back();
}

function hidePage() {
  const v = $(".viewer");
  const { name } = pageOpen;
  pageOpen = null;
  v.hidden = true;
  v.innerHTML = "";
  v.className = "viewer";
  v.role = v.ariaModal = v.ariaLabel = null;
  setBehindInert(false);
  $(`.row[data-i="${VIEW.findIndex((p) => p.name === name)}"] .row-main`)?.focus({ preventScroll: true });
}

// Back, Forward and a reload show what their history entry names.
function restorePage() {
  if (pageOpen) hidePage();
  const { page: name, opened } = history.state ?? {};
  if (!name || opened <= Number(sessionStorage.getItem("syncem.pageClosed"))) return;
  const p = VIEW.find((p) => p.name === name);
  if (p) showPage(p);
  else history.replaceState(null, "");
}
addEventListener("popstate", restorePage);
addEventListener("message", (event) => {
  if (pageOpen && event.data?.close && event.source === $(".share-frame")?.contentWindow) closePage();
});

/* ---------- uploads ---------- */
const queue = [];
let active = 0;
const CONCURRENCY = 3;

// Names claimed by uploads in this page, so parallel uploads of the same name don't collide.
const claimed = new Set();
async function freeName(rel) {
  const segs = rel.split("/");
  const last = segs.pop();
  const dot = last.lastIndexOf(".");
  const stem = dot > 0 ? last.slice(0, dot) : last;
  const ext = dot > 0 ? last.slice(dot) : "";
  for (let n = 0; n < 100; n++) {
    const name = n ? `${stem} (${n})${ext}` : last;
    const candidate = [...segs, name].join("/");
    if (claimed.has(candidate)) continue;
    claimed.add(candidate);
    const res = await api(DIR_URL + enc(candidate.split("/")), { method: "HEAD" });
    if (res.status === 404) return candidate;
  }
  throw new Error(i18n("ui.could-not-find-an-available-name"));
}

function enqueue(items) {
  if (!items.length) return;
  const panel = $(".uploads");
  panel.hidden = false;
  if (!$(".uploads-head", panel)) {
    panel.innerHTML = `<div class="uploads-head"><span class="up-title"></span><button hidden>${i18n("ui.hide")}</button></div>`;
    $(".uploads-head button", panel).onclick = () => {
      queue.splice(0, queue.length);
      panel.hidden = true;
      panel.innerHTML = "";
    };
  }
  for (const it of items) {
    const el = document.createElement("div");
    el.className = "up";
    el.innerHTML = `<div class="up-name"></div><div class="up-stat">${i18n("ui.waiting")}</div><div class="bar"><i></i></div>`;
    $(".up-name", el).textContent = it.rel;
    panel.appendChild(el);
    queue.push({ ...it, el, state: "wait" });
  }
  updateUploadHead();
  pump();
}

function updateUploadHead() {
  const panel = $(".uploads");
  const done = queue.filter((u) => u.state === "done").length;
  const failed = queue.filter((u) => u.state === "fail").length;
  const finished = done + failed === queue.length;
  $(".up-title", panel).textContent = finished
    ? `${i18n("ui.uploaded")}${done}/${queue.length}${failed ? ` · ${i18nCount("ui.errorCount", failed)}` : ""}`
    : `${i18n("ui.uploading")}${done + failed}/${queue.length}`;
  $(".uploads-head button", panel).hidden = !finished;
}

function pump() {
  while (active < CONCURRENCY) {
    const u = queue.find((x) => x.state === "wait");
    if (!u) break;
    u.state = "run";
    active++;
    upload(u).finally(() => {
      active--;
      updateUploadHead();
      if (!queue.some((x) => x.state === "wait" || x.state === "run")) refresh();
      pump();
    });
  }
}

async function upload(u) {
  const stat = $(".up-stat", u.el);
  const bar = $(".bar > i", u.el);
  try {
    const rel = await freeName(u.rel);
    if (rel !== u.rel) $(".up-name", u.el).textContent = rel;
    await new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      let t0 = performance.now();
      xhr.open("PUT", abs(DIR_URL + enc(rel.split("/"))));
      xhr.upload.onprogress = (e) => {
        if (!e.lengthComputable) return;
        const pct = (e.loaded / e.total) * 100;
        const speed = e.loaded / Math.max((performance.now() - t0) / 1000, 0.001);
        bar.style.width = pct + "%";
        stat.textContent = `${Math.floor(pct)}% · ${fmtSize(speed)}/s`;
      };
      xhr.onload = () => (xhr.status < 300 ? resolve() : reject(new Error(`${xhr.status} ${xhr.responseText || xhr.statusText}`)));
      xhr.onerror = () => reject(new Error(i18n("ui.connection-lost")));
      xhr.send(u.file);
    });
    u.state = "done";
    u.el.classList.add("done");
    bar.style.width = "100%";
    stat.textContent = fmtSize(u.file.size) + " ✓";
  } catch (err) {
    u.state = "fail";
    u.el.classList.add("fail");
    stat.textContent = i18n("ui.error.prefix") + err.message;
  }
}

async function walkEntry(entry, prefix, out) {
  if (entry.isFile) {
    const file = await new Promise((res, rej) => entry.file(res, rej));
    out.push({ file, rel: prefix + file.name });
  } else if (entry.isDirectory) {
    const reader = entry.createReader();
    let batch;
    do {
      batch = await new Promise((res, rej) => reader.readEntries(res, rej));
      for (const e of batch) await walkEntry(e, prefix + entry.name + "/", out);
    } while (batch.length);
  }
}

function setupUpload() {
  if (!DATA.allow_upload || DATA.kind !== "Index" || Q) return;
  const label = $("#upload");
  const input = $("input", label);
  label.hidden = false;
  $("#new-folder").hidden = false;
  $("#new-folder").onclick = newFolder;
  input.onchange = () => {
    enqueue([...input.files].map((file) => ({ file, rel: file.name })));
    input.value = "";
  };

  const zone = $(".dropzone");
  let depth = 0;
  const hasFiles = (e) => [...(e.dataTransfer?.types || [])].includes("Files");
  document.addEventListener("dragenter", (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    depth++;
    zone.hidden = false;
  });
  document.addEventListener("dragover", (e) => { if (hasFiles(e)) e.preventDefault(); });
  document.addEventListener("dragleave", () => { if (--depth <= 0) { depth = 0; zone.hidden = true; } });
  document.addEventListener("drop", async (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    depth = 0;
    zone.hidden = true;
    const entries = [...e.dataTransfer.items].map((i) => i.webkitGetAsEntry?.()).filter(Boolean);
    const files = [...e.dataTransfer.files];
    let items = [];
    if (entries.length) await Promise.all(entries.map((en) => walkEntry(en, "", items)));
    else items = files.map((file) => ({ file, rel: file.name }));
    enqueue(items);
  });
  document.addEventListener("paste", (e) => {
    if (e.target.closest("input, textarea")) return;
    const files = [...(e.clipboardData?.files || [])];
    if (!files.length) return;
    const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-");
    enqueue(files.map((file) => ({
      file,
      rel: file.name === "image.png" ? `paste-${stamp}.png` : file.name,
    })));
  });
  window.addEventListener("beforeunload", (e) => {
    if (queue.some((u) => u.state === "wait" || u.state === "run")) e.preventDefault();
  });
}

/* ---------- edit / view a text file ---------- */
async function setupEditor() {
  $(".toolbar").hidden = true;
  $(".files").hidden = true;
  const url = ROOT + enc(SEGS);
  if (!DATA.editable) {
    const empty = $(".empty");
    empty.hidden = false;
    $(".empty-title").textContent = i18n("ui.can-t-preview-this-file");
    $(".empty-sub").innerHTML = `<a class="chip" href="${url}" download>${svg("download")}${i18n("ui.download")}</a>`;
    return;
  }
  const ed = $(".editor");
  const ta = $("textarea", ed);
  ed.hidden = false;
  try {
    ta.value = await (await ok(await api(url, { cache: "no-store" }))).text();
  } catch (err) {
    toast(i18n("ui.could-not-read-file") + err.message, true);
  }
  const writable = DATA.kind === "Edit" && DATA.allow_upload;
  ta.readOnly = !writable;
  if (!writable) return;
  const save = $("#save");
  save.hidden = false;
  save.onclick = async () => {
    try {
      await ok(await api(url, { method: "PUT", body: ta.value }));
      toast(i18n("ui.saved"));
    } catch (err) {
      toast(i18n("ui.save-failed") + err.message, true);
    }
  };
}

/* ---------- boot ---------- */
// Formats the browser cannot decode (e.g. HEIC on desktop) fall back to the generic icon.
document.addEventListener("error", (e) => {
  if (e.target.tagName === "IMG" && e.target.parentElement?.classList.contains("thumb")) {
    e.target.parentElement.innerHTML = svg("img");
  }
}, true);

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") { closeSheet(); closeViewer(); }
  if (e.key === "ArrowRight") stepViewer(1);
  if (e.key === "ArrowLeft") stepViewer(-1);
  if ((e.metaKey || e.ctrlKey) && e.key === "s" && !$("#save").hidden) { e.preventDefault(); $("#save").click(); }
});

renderCrumbs();
setupHeader();
setupNodes();
if (DATA.kind === "Index") {
  setupList();
  restorePage();
  setupUpload();
} else {
  setupEditor();
}

function decodeBase64(b64) {
  const bin = atob(b64);
  const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
  return new TextDecoder().decode(bytes);
}
