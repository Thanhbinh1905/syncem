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
};
const svg = (name) => `<svg viewBox="0 0 24 24" aria-hidden="true">${ICON[name]}</svg>`;
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

const TABS = [
  { id: "account", label: "Tài khoản", control: true },
  { id: "users", label: "Người dùng", admin: true, control: true },
  { id: "machines", label: "Máy", admin: true, control: true },
  { id: "access", label: "Truy cập", admin: true },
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
  return new Date(unix * 1000).toLocaleDateString("vi-VN");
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
    return `<a class="${cls}" href="#${t.id}"${far ? ` data-far="${t.id}" title="Mở trên máy điều khiển"` : ""}${t.id === tab.id ? ' aria-current="page"' : ""}>${esc(t.label)}${far ? svg("out") : ""}</a>`;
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
    <section class="section card">
      <h2>Xin chào, ${esc(D.user)} ${D.admin ? '<span class="badge admin">admin</span>' : ""}</h2>
      <p class="lead">${D.admin ? "Bạn thấy mọi máy và mọi thư mục." : "Bạn thấy những thư mục admin đã chia sẻ cho bạn."}</p>
    </section>

    <section class="section card">
      <h2>Đổi mật khẩu</h2>
      <p class="lead">Mọi phiên khác sẽ bị đăng xuất, kể cả token.</p>
      <form id="pw">
        <input type="text" name="username" value="${esc(D.user)}" autocomplete="username" hidden>
        <label class="f"><span>mật khẩu hiện tại</span><input type="password" name="old" autocomplete="current-password" required></label>
        <div class="cols">
          <label class="f"><span>mật khẩu mới (ít nhất 8 ký tự)</span><input type="password" name="new" autocomplete="new-password" minlength="8" required></label>
          <label class="f"><span>nhập lại</span><input type="password" name="confirm" autocomplete="new-password" minlength="8" required></label>
        </div>
        <div class="actions"><button class="btn primary small" type="submit">Đổi mật khẩu</button></div>
      </form>
    </section>

    <section class="section card">
      <h2>Gắn ổ đĩa và token</h2>
      <p class="lead">Gắn ổ của một máy vào Finder, File Explorer hay Files qua WebDAV, hoặc tạo token cho agent và script.</p>
      <div class="actions">
        <button type="button" class="btn small" id="new-agent">${svg("plus")}Token cho agent</button>
        <button type="button" class="btn primary small" id="new-mount">${svg("plus")}Gắn ổ đĩa</button>
      </div>
      <h3>Token đang dùng</h3>
      ${tokens.length ? `<ul class="items">${tokens.map(sessionItem).join("")}</ul>` : '<p class="empty-line">Chưa có token nào.</p>'}
    </section>

    <section class="section card">
      <h2>Thiết bị đang đăng nhập</h2>
      <ul class="items">${browsers.map(sessionItem).join("")}</ul>
    </section>`;

  $("#pw").onsubmit = (e) => {
    e.preventDefault();
    const f = e.target;
    if (f.new.value !== f.confirm.value) return toast("Hai mật khẩu mới chưa giống nhau.", true);
    busy($("button[type=submit]", f), async () => {
      await call("POST", "/api/me/password", { old: f.old.value, new: f.new.value });
      toast("Đã đổi mật khẩu");
      render();
    });
  };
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
  const order = { domain: 0, relay: 1, tailscale: 2, extra: 3 };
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
    <p class="hint">Dùng được một lần, hết hạn sau 7 ngày. Người nhận cần tới được địa chỉ này: Tailscale chỉ dùng được khi họ cùng tailnet.</p>
    <div class="sheet-buttons">
      ${navigator.share ? `<button type="button" class="btn" data-share>${svg("share")}Gửi</button>` : ""}
      <button type="button" class="btn primary" data-cancel>Xong</button>
    </div>`, { wide: true, onClose: render });
  const sel = $("select[name=base]", sheet);
  if (sel) sel.onchange = () => {
    $("[data-link]", sheet).innerHTML = copyBox(link(sel.value), "đường link");
    bindCopy(sheet);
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
      <h2><span class="grow">Người dùng</span><button type="button" class="btn primary small" id="invite">${svg("plus")}Mời người</button></h2>
      <p class="lead">Mỗi người có tài khoản riêng và chỉ thấy những thư mục bạn chia sẻ.</p>
      <ul class="items">${users.users.map(userItem).join("")}</ul>
    </section>
    <section class="section card">
      <h2>Lời mời đang chờ</h2>
      ${invites.invites.length ? `<ul class="items">${invites.invites.map((i) => `
        <li class="item">
          <div class="item-main">
            <div class="item-title">${esc(i.name)}${i.user_id ? ' <span class="badge">đặt lại mật khẩu</span>' : i.role === "admin" ? ' <span class="badge admin">admin</span>' : ""}</div>
            <div class="item-sub">Tạo ${esc(fmtAgo(i.created))} · ${esc(fmtLeft(i.expires))}</div>
          </div>
          <button type="button" class="link-btn danger" data-uninvite="${esc(i.id)}">Huỷ</button>
        </li>`).join("")}</ul>` : '<p class="empty-line">Không có lời mời nào.</p>'}
    </section>
    <section class="section card">
      <h2>Mọi phiên đăng nhập</h2>
      <ul class="items">${sessions.sessions.map((s) => `
        <li class="item">
          <div class="item-main">
            <div class="item-title">${esc(s.user_name)} · ${esc(s.name || kindName(s))}</div>
            <div class="item-sub">${esc(kindName(s))} · dùng ${esc(fmtAgo(s.last_seen || s.created))}${s.last_ip ? " · " + esc(s.last_ip) : ""}</div>
          </div>
          <button type="button" class="link-btn danger" data-kill="${esc(s.id)}">Kết thúc</button>
        </li>`).join("")}</ul>
    </section>`;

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

const addrLine = (a) => `<div class="item-sub addr"><span class="kind">${esc(P.label(a.kind))}:</span> <span>${esc(a.url)}</span></div>`;

async function pageMachines(view) {
  const draw = async () => {
    const { nodes } = await call("GET", "/api/admin/nodes");
    view.innerHTML = `
      <section class="section card">
        <h2><span class="grow">Máy</span><button type="button" class="btn primary small" id="add-node">${svg("plus")}Thêm máy</button></h2>
        <p class="lead">Mỗi máy giữ ổ của riêng nó. Tài khoản và quyền được quản lý ở máy điều khiển.</p>
        <ul class="items">${nodes.map((n) => `
          <li class="item">
            <span class="dot${n.online ? " on" : ""}" title="${n.online ? "Đang bật" : "Đang tắt"}"></span>
            <div class="item-main">
              <div class="item-title">${esc(n.name)}${n.self ? ' <span class="badge me">máy này</span>' : ""}${n.id === D.control_node ? ' <span class="badge admin">điều khiển</span>' : ""}</div>
              <div class="item-sub">${n.online ? "Đang bật" : "Lần cuối thấy " + esc(fmtAgo(n.last_seen))}${n.version ? " · " + esc(n.version) : ""}</div>
              ${n.addrs.length ? n.addrs.map(addrLine).join("") : '<div class="item-sub">Chưa có địa chỉ</div>'}
            </div>
            <button type="button" class="icon-btn" data-node="${esc(n.id)}" aria-label="Tuỳ chọn cho ${esc(n.name)}">${svg("more")}</button>
          </li>`).join("")}</ul>
      </section>`;
    $("#add-node").onclick = joinSheet;
    $$("[data-node]", view).forEach((b) => (b.onclick = () => nodeMenu(nodes.find((n) => n.id === b.dataset.node))));
  };
  await draw();
  if (!view.isConnected) return;
  const t = setInterval(() => !sheetClose && draw().catch(() => {}), 10000);
  stopTimers.push(() => clearInterval(t));
}

function nodeMenu(n) {
  const items = [];
  if (!n.self) {
    items.push({ label: "Mở file của máy này", run: () => openNode(n, "/") });
    items.push({ label: "Tên và cách truy cập", run: () => openNode(n, "/__syncem/manage#access") });
  } else {
    items.push({ label: "Tên và cách truy cập", run: () => (location.hash = "access") });
  }
  if (n.id !== D.control_node) {
    items.push({ label: "Gỡ khỏi hệ thống", danger: true, run: async () => {
      if (!(await confirmSheet({ title: `Gỡ ${n.name}?`, desc: "Máy đó ngừng nhận tài khoản và quyền ngay. File trên ổ của nó vẫn giữ nguyên. Muốn thêm lại thì cần mã tham gia mới.", confirm: "Gỡ" }))) return;
      try {
        await call("DELETE", "/api/admin/nodes/" + encodeURIComponent(n.id));
        toast("Đã gỡ");
        render();
      } catch (err) {
        toast(err.message, true);
      }
    } });
  }
  menuSheet(n.name, items);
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
    <p class="desc">Máy mới cần tới được máy điều khiển qua ít nhất một địa chỉ dưới đây.</p>
    <form>
      ${addrs.map((a) => `<label class="tick"><input type="checkbox" name="url" value="${esc(a.url)}"${isLoopback(a.url) ? "" : " checked"}> ${esc(P.label(a.kind))}: ${esc(a.url)}</label>`).join("")}
      <label class="f"><span>địa chỉ khác (nếu có)</span><input name="other" placeholder="http://192.168.1.10:5000" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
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

async function pageAccess(view) {
  const a = await call("GET", "/api/node/access");
  const s = a.settings;
  const st = a.status;
  const hasCert = (h) => st.certificates.includes(h.split(":")[0]);
  view.innerHTML = `
    <form id="access">
      <section class="section card">
        <h2>Truy cập ${esc(s.name)}</h2>
        <p class="lead">Các cách để thiết bị khác tới được máy này. Thiết bị tự chọn đường nhanh nhất đang dùng được, mọi đường ra Internet đều mã hoá.</p>
        <label class="f"><span>tên máy</span><input name="name" value="${esc(s.name)}" required autocomplete="off"></label>
      </section>

      <section class="section card">
        <h2>Tailscale ${a.tailscale ? '<span class="badge ok">đang dùng</span>' : '<span class="badge">chưa bật</span>'}</h2>
        ${a.tailscale
          ? `<p class="lead">Thiết bị cùng tailnet vào được qua <code>${esc(a.tailscale)}</code>.</p>`
          : `<p class="lead">Nếu máy có Tailscale, chạy lệnh này để thiết bị cùng tailnet vào bằng HTTPS: <code>tailscale serve --bg ${esc(a.port || "5000")}</code>. syncem tự nhận ra trong vòng một phút.</p>`}
      </section>

      <section class="section card">
        <h2>Tên miền riêng ${s.domain ? (st.tls_error ? '<span class="badge warn">lỗi</span>' : st.tls_addr ? '<span class="badge ok">đang chạy</span>' : "") : '<span class="badge">chưa bật</span>'}</h2>
        <p class="lead">Trỏ DNS của tên miền về IP công khai của máy này và mở cổng trên router. syncem tự xin chứng chỉ Let's Encrypt.</p>
        <div class="cols">
          <label class="f"><span>tên miền</span><input name="domain" value="${esc(s.domain || "")}" placeholder="files.example.com" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
          <label class="f"><span>cổng HTTPS trên máy này</span><input name="tls_addr" value="${esc(s.tls_addr || "")}" placeholder="443" inputmode="numeric" autocomplete="off"></label>
        </div>
        ${s.domain ? `<p class="hint">${st.tls_error ? esc("Không mở được cổng: " + st.tls_error) : hasCert(s.domain) ? "Đã có chứng chỉ." : "Chứng chỉ được cấp ở lần truy cập đầu tiên, cần cổng 443 từ Internet tới được cổng này."}</p>` : ""}
      </section>

      <section class="section card">
        <h2>Điểm hẹn trên VPS ${s.relay_host ? (st.relay_up ? '<span class="badge ok">đã kết nối</span>' : '<span class="badge warn">chưa kết nối</span>') : '<span class="badge">chưa bật</span>'}</h2>
        <p class="lead">Khi máy này không mở được cổng ra Internet. Chạy <code>syncem relay</code> trên một VPS để lấy mã ghép, rồi trỏ DNS của tên dưới đây về IP của VPS. VPS chỉ chuyển tiếp dữ liệu đã mã hoá, không đọc được gì.</p>
        <label class="f"><span>mã ghép</span><input name="relay_code" value="${esc(s.relay_code || "")}" placeholder="sr1...." autocomplete="off" autocapitalize="off" spellcheck="false"></label>
        <label class="f"><span>tên miền trỏ về VPS</span><input name="relay_host" value="${esc(s.relay_host || "")}" placeholder="pc.example.com" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
        ${s.relay_host ? `<p class="hint">${st.relay_up ? (hasCert(s.relay_host) ? "Đã có chứng chỉ." : "Chứng chỉ được cấp ở lần truy cập đầu tiên.") : esc(st.relay_error || "Đang kết nối...")}</p>` : ""}
      </section>

      <section class="section card">
        <h2>Địa chỉ khác</h2>
        <p class="lead">Những địa chỉ khác dẫn tới máy này, ví dụ trong mạng LAN hoặc qua một proxy. Mỗi dòng một địa chỉ.</p>
        <label class="f"><textarea name="extra" rows="3" placeholder="http://192.168.1.10:5000" aria-label="Địa chỉ khác" spellcheck="false" autocapitalize="off">${esc((s.extra || []).join("\n"))}</textarea></label>
      </section>
      <div class="savebar"><button type="submit" class="btn primary">Lưu thay đổi</button></div>
    </form>

    <section class="section card">
      <h2><span class="grow">Địa chỉ của máy này</span><button type="button" class="btn small" id="check">Kiểm tra</button></h2>
      <p class="lead">Kiểm tra gọi thử từng địa chỉ qua mạng thật, đi qua cả điểm hẹn.</p>
      <ul class="items" id="addrs">${a.addrs.length ? a.addrs.map((x) => `<li class="item"><div class="item-main"><div class="item-title addr"><span class="kind">${esc(P.label(x.kind))}:</span> <span>${esc(x.url)}</span> <span class="res" data-res="${esc(x.url)}"></span></div></div></li>`).join("") : '<li class="empty-line">Chưa có địa chỉ nào ngoài máy này.</li>'}</ul>
    </section>`;

  $("#access").onsubmit = (e) => {
    e.preventDefault();
    const f = e.target;
    busy($("button[type=submit]", f), async () => {
      await call("PUT", "/api/node/access", {
        name: f.name.value, domain: f.domain.value, tls_addr: f.tls_addr.value,
        relay_code: f.relay_code.value, relay_host: f.relay_host.value,
        extra: f.extra.value.split("\n").map((x) => x.trim()).filter(Boolean),
      });
      toast("Đã lưu");
      D.node_name = f.name.value.trim();
      await pageAccess(view);
    });
  };
  $("#check").onclick = (e) => busy(e.currentTarget, async () => {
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
