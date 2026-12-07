"use strict";

const RelayInstall = {
  command(domain) {
    const host = domain.trim();
    return "curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sudo sh -s -- --relay " +
      (/^[a-z0-9][a-z0-9.-]*$/i.test(host) ? host : "<domain>");
  },
  box(domain) {
    return `<div class="relay-install">${copyBox(this.command(domain), i18n("ui.install-command"))}
      <p class="hint">${i18n("manage.relay.installDNS")}</p></div>`;
  },
  bind(sheet, field) {
    const box = $(".relay-install", sheet);
    const update = () => {
      const command = this.command(field.value);
      $("[data-copy-value]", box).textContent = command;
      $("[data-copy]", box).dataset.copy = command;
    };
    field.addEventListener("input", update);
    update();
  },
};

const ACCESS_TILES = {
  domain: { title: "ui.custom-domain", icon: "link", empty: "manage.access.domainEmpty" },
  relay: { title: "ui.relay", icon: "server", empty: "manage.access.relayEmpty" },
  extra: { title: "ui.other-addresses", icon: "pin", empty: "manage.access.extraEmpty" },
};
const ACCESS_TILE_ORDER = Object.keys(ACCESS_TILES);

function accessIssue(kind, raw) {
  const text = raw.toLowerCase();
  if (kind === "relay") {
    if (/no such host|name or service not known|server misbehaving/.test(text)) return "relayDNS";
    if (/wrong relay secret|does not match the pairing code|invalid relay pairing code/.test(text)) return "relayCode";
    if (/point dns/.test(text)) return "relayClaim";
    if (/dial tcp|network is unreachable|connection refused/.test(text)) return "relayPort";
    return "relayDown";
  }
  if (/nxdomain|no such host|no valid (a|aaaa) records|incorrect (a|aaaa) record|another machine|dns problem/.test(text)) return "domainDNS";
  if (/bind:|listen tcp/.test(text)) return "domainListen";
  if (/timeout during connect|connection refused|port 443.*unreachable/.test(text) && !/\/directory|registering acme/.test(text)) return "domainPort";
  return "domainTLS";
}

function issueText(issue, part) {
  return i18n(`manage.access.issue.${issue}.${part}`);
}

function accessStates({ settings: s, status: st, addrs }) {
  const certificate = (host) => i18n(st.certificates.includes(host.split(":")[0]) ? "ui.certificate-issued" : "manage.access.certificatePending");
  const state = (kind, label, detail, tone = "", raw = "") => ({
    label, detail, tone, raw, issue: tone === "warn" ? accessIssue(kind, raw) : "",
  });
  const disabled = (kind) => state(kind, "ui.not-enabled", i18n(ACCESS_TILES[kind].empty));
  const connecting = (kind, detail) => state(kind, "ui.connecting", detail, "wait");
  const relayHost = addrs.find((a) => a.kind === "relay")?.via || "";
  const extra = (s.extra || []).length;
  return {
    domain: !s.domain ? disabled("domain") : st.domain_warning ? state("domain", "ui.error.status", "", "warn", st.tls_error || "")
      : st.tls_addr && !st.tls_error ? state("domain", "ui.running", `${s.domain} · ${certificate(s.domain)}`, "ok") : connecting("domain", s.domain),
    relay: st.relay_warning ? state("relay", "ui.disconnected", "", "warn", s.relay_note || st.relay_error || "")
      : !s.relay_host && !s.relay_note ? disabled("relay")
      : st.relay_up && !s.relay_note ? state("relay", "ui.connected.status", `${shortVia(relayHost || s.relay_host)} · ${certificate(s.relay_host)}`, "ok") : connecting("relay", shortVia(relayHost || s.relay_host || s.relay_target || "")),
    extra: state("extra", extra ? (extra === 1 ? "manage.access.oneAddress" : "manage.access.addresses") : "manage.access.noAddresses", i18n(extra ? "manage.access.extraSet" : ACCESS_TILES.extra.empty), extra ? "ok" : ""),
  };
}

function accessBadge(state, params) {
  return `<span class="badge${state.tone && state.tone !== "wait" ? " " + state.tone : ""}">${state.tone === "wait" ? '<span class="spin" aria-hidden="true"></span>' : state.tone === "warn" ? '<span aria-hidden="true">⚠ </span>' : ""}${i18n(state.label, params)}</span>`;
}

const accessIssueBody = (state) => !state.issue ? "" : `
  <div class="access-issue">
    <p><strong>${issueText(state.issue, "cause")}</strong></p>
    <p>${issueText(state.issue, "fix")}</p>
    ${["relayDNS", "relayCode"].includes(state.issue) ? copyBox("sudo cat /var/lib/syncem-relay/pairing-code", i18n("manage.relay.readCode")) : ""}
    ${state.raw ? `<details><summary>${i18n("manage.access.technicalDetails")}</summary><p><code>${esc(state.raw)}</code></p></details>` : ""}
  </div>`;

function advancedTiles() {
  return `<div class="tiles live advanced-tiles">${Object.entries(ACCESS_TILES).map(([kind, tile]) => `<div class="advanced-tile"${kind === "relay" ? ' id="access-relay"' : ""}>
    <button type="button" class="tile" data-advanced="${kind}" aria-haspopup="dialog">
      <span class="ico">${svg(tile.icon)}</span><span class="tile-t">${i18n(tile.title)}</span>
      <span class="tile-s" aria-live="polite"></span>
    </button>
    ${kind === "relay" ? `<button type="button" class="icon-btn info-btn" id="relay-info" aria-haspopup="dialog" aria-label="${i18n("manage.relay.info.title")}" title="${i18n("manage.relay.info.title")}">${svg("info")}</button>` : ""}
  </div>`).join("")}</div>`;
}

function paintAccessDot(st) {
  const dot = $(".access-dot");
  const link = dot.parentElement;
  const warning = !!(st.relay_warning || st.domain_warning);
  dot.hidden = !warning;
  link.setAttribute("aria-label", i18n("ui.access") + (warning ? `: ${i18n("ui.needs-review")}` : ""));
}

function paintAccessSheet(a, states) {
  const content = $("[data-access-sheet]", $(".sheet"));
  if (!content || content.dataset.revision !== a.revision) return;
  const state = states[content.dataset.accessSheet];
  const issue = $("[data-live-issue]", content);
  const key = JSON.stringify([state.issue, state.raw]);
  if (key !== issue.dataset.key) {
    const open = $("details", issue)?.open;
    issue.innerHTML = accessIssueBody(state);
    const details = $("details", issue);
    if (open && details) details.open = true;
    bindCopy(issue);
    issue.dataset.key = key;
  }
  const badge = $("[data-live-badge]", content);
  if (badge && badge.dataset.label !== state.label) {
    badge.innerHTML = accessBadge(state);
    badge.dataset.label = state.label;
  }
  const cert = $("[data-live-cert]", content);
  if (cert) cert.textContent = i18n(a.status.certificates.includes(a.settings.relay_host) ? "ui.certificate-issued" : "manage.access.certificatePending");
  const change = $("[data-relay-change]", content);
  if (change) {
    const label = i18n(state.issue ? "manage.relay.pasteCode" : "manage.relay.change");
    if (change.textContent !== label) change.textContent = label;
  }
}

function paintAdvanced(view, a) {
  const states = accessStates(a);
  const warning = Object.values(states).some((state) => state.tone === "warn");
  const advanced = $('[data-fold="access-advanced"]', view);
  if (warning && advanced.dataset.warning !== "true") advanced.open = true;
  advanced.dataset.warning = warning;
  const badge = $("#adv-badge", advanced);
  const badgeHTML = warning ? `<span class="badge warn">${i18n("ui.needs-review")}</span>` : "";
  if (badge.innerHTML !== badgeHTML) badge.innerHTML = badgeHTML;
  paintAccessSheet(a, states);
  const cards = $$('[data-advanced]', advanced);
  for (const tile of cards) {
    const state = states[tile.dataset.advanced];
    tile.parentElement.classList.toggle("warning", state.tone === "warn");
    const line = $(".tile-s", tile);
    const html = `${accessBadge(state, { count: (a.settings.extra || []).length })}<span class="advanced-detail">${esc(state.issue ? issueText(state.issue, "cause") : state.detail)}</span>`;
    if (line.dataset.last !== html) {
      line.innerHTML = html;
      line.dataset.last = html;
    }
  }
  cards.sort((p, q) => Number(q.parentElement.classList.contains("warning")) - Number(p.parentElement.classList.contains("warning")) ||
    ACCESS_TILE_ORDER.indexOf(p.dataset.advanced) - ACCESS_TILE_ORDER.indexOf(q.dataset.advanced));
  const grid = $(".advanced-tiles", advanced);
  const focus = document.activeElement;
  cards.forEach((tile, i) => {
    const card = tile.parentElement;
    if (grid.children[i] !== card) grid.insertBefore(card, grid.children[i]);
  });
  if (grid.contains(focus) && focus !== document.activeElement) focus.focus({ preventScroll: true });
}

const accessField = (label, name, value = "", options = "") => `<label class="f"><span>${label}</span><input name="${name}" value="${esc(value)}" ${options} autocomplete="off" autocapitalize="off" spellcheck="false"></label>`;
const accessDone = () => `<button type="button" class="btn" data-cancel>${i18n("ui.done")}</button>`;
const accessSave = () => `<button type="submit" class="btn primary">${i18n("ui.save-changes")}</button>`;

function editAccess(kind, a, opener, save, editing = false) {
  const s = a.settings;
  const tile = ACCESS_TILES[kind];
  const summary = kind === "relay" && !editing && (s.relay_host || s.relay_note);
  let body;
  if (kind === "domain") {
    body = `<p class="hint">${i18n("ui.point-the-domain-s-dns-to-the-public-ip-of")}${esc(s.name)}${i18n("ui.and-open-a-router-port-syncem-requests-a-let-s-encrypt")}</p>
      <form><div class="cols">
        ${accessField(i18n("ui.domain.label"), "domain", s.domain, `placeholder="${i18n("manage.domain.example")}"`)}
        ${accessField(i18n("ui.https-port-on") + esc(s.name), "tls_addr", s.tls_addr, 'placeholder="443"')}
      </div><div class="sheet-buttons">${accessDone()}${accessSave()}</div></form>`;
  } else if (kind === "relay" && summary) {
    const via = a.addrs.find((x) => x.kind === "relay")?.via;
    const host = s.relay_host || s.relay_target;
    body = `<dl class="facts access-relay-facts">
      <div><dt>${i18n("ui.relay-address")}</dt><dd>${esc(via || i18n("ui.unknown"))}</dd></div>
      <div><dt>${i18n("manage.relay.claimedDomain")}</dt><dd>${esc(host || i18n("ui.unknown"))}</dd></div>
      <div><dt>${i18n("ui.status")}</dt><dd data-live-badge aria-live="polite"></dd></div>
      <div><dt>${i18n("manage.access.certificate")}</dt><dd data-live-cert></dd></div>
    </dl><div class="sheet-buttons">
      <button type="button" class="btn danger" data-disconnect>${i18n("manage.relay.disconnect")}</button>
      <button type="button" class="btn primary" data-relay-change></button>
    </div>`;
  } else if (kind === "relay") {
    const domain = s.relay_host || s.relay_target || "";
    body = `<form>
      ${accessField(i18n("ui.domain-pointing-to-the-vps"), "relay_host", domain, 'placeholder="pc.example.com" required')}
      ${RelayInstall.box(domain)}
      ${accessField(i18n("manage.relay.pairingCode"), "relay_code", "", 'type="password" placeholder="sr1.…" required')}
      <div class="sheet-buttons">${accessDone()}${accessSave()}</div>
    </form>`;
  } else {
    body = `<ul class="items access-extra">${(s.extra || []).map((url, i) => `<li class="item">
      <span class="item-main url">${esc(url)}</span>
      <button type="button" class="icon-btn" data-remove-extra="${i}" aria-label="${esc(i18n("manage.access.removeAddress", { url }))}" title="${i18n("ui.remove.action")}">${svg("close")}</button>
    </li>`).join("") || `<li class="empty-line">${i18n("manage.access.noAddresses")}</li>`}</ul>
    <form>${accessField(i18n("manage.access.newAddress"), "extra", "", 'type="url" placeholder="http://192.168.1.10:7460" required')}
      <div class="sheet-buttons">${accessDone()}<button type="submit" class="btn primary">${i18n("manage.access.addAddress")}</button></div>
    </form>`;
  }
  const sheet = openSheet(`<div data-access-sheet="${kind}" data-revision="${esc(a.revision)}">
    <div class="access-sheet-head"><h3 id="access-sheet-title" tabindex="-1">${i18n(tile.title)}</h3>
      ${summary ? `<button type="button" class="icon-btn" data-cancel aria-label="${i18n("ui.close")}">${svg("close")}</button>` : ""}
    </div><div data-live-issue></div>${body}</div>`, {
    onClose: () => { sheet.removeAttribute("aria-labelledby"); opener.focus({ preventScroll: true }); },
  });
  sheet.setAttribute("aria-labelledby", "access-sheet-title");
  paintAccessSheet(a, accessStates(a));
  $("#access-sheet-title", sheet).focus({ preventScroll: true });
  const submit = (button, changes) => busy(button, async () => {
    const next = await save(a, changes);
    if (!button.isConnected) return;
    if (kind === "extra") editAccess(kind, next, opener, save);
    else closeSheet();
  });
  const change = $("[data-relay-change]", sheet);
  if (change) change.onclick = () => editAccess(kind, a, opener, save, true);
  const disconnect = $("[data-disconnect]", sheet);
  if (disconnect) disconnect.onclick = () => submit(disconnect, { relay_host: "", relay_code: "" });
  $$("[data-remove-extra]", sheet).forEach((b) => (b.onclick = () => submit(b, { extra: s.extra.filter((_, i) => i !== +b.dataset.removeExtra) })));
  const form = $("form", sheet);
  if (!form) return;
  if (kind === "relay") RelayInstall.bind(sheet, form.elements.relay_host);
  if (kind === "extra") form.elements.extra.oninput = () => form.elements.extra.setCustomValidity("");
  form.onsubmit = (e) => {
    e.preventDefault();
    const values = Object.fromEntries([...new FormData(form)].map(([k, v]) => [k, v.trim()]));
    if (kind === "domain") values.tls_addr = values.domain ? values.tls_addr || "443" : "";
    if (kind === "extra") {
      const field = form.elements.extra;
      let url;
      try { url = new URL(values.extra); } catch {}
      if (!/^https?:\/\//i.test(values.extra) || !url?.hostname || url.username || url.password || url.search || url.hash) {
        field.setCustomValidity(i18n("manage.access.invalidAddress"));
      } else {
        const clean = (v) => new URL(v).href.replace(/\/+$/, "");
        values.extra = clean(values.extra);
        if ((s.extra || []).some((x) => { try { return clean(x) === values.extra; } catch { return false; } })) {
          field.setCustomValidity(i18n("manage.access.duplicateAddress"));
        }
      }
      if (!field.reportValidity()) return;
      values.extra = [...(s.extra || []), values.extra];
    }
    submit($("button[type=submit]", form), values);
  };
}
