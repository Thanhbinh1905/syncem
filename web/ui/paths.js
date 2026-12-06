"use strict";
// Finding the fastest way to a node, and carrying the login to another origin.
// Shared by every page.
window.SyncemPaths = (() => {
  const KIND = document.documentElement.lang === "en"
    ? { tailscale: "Tailscale", funnel: "Tailscale Funnel", domain: "Domain", relay: i18n("ui.relay"), extra: "Direct" }
    : { tailscale: "Tailscale", funnel: "Tailscale Funnel", domain: i18n("ui.domain"), relay: i18n("ui.relay"), extra: i18n("ui.direct") };

  const origin = (u) => { try { return new URL(u).origin; } catch { return ""; } };

  // probe asks a node's ping endpoint and times the round trip.
  async function probe(url, timeout = 2500) {
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), timeout);
    const start = performance.now();
    try {
      const r = await fetch(url.replace(/\/$/, "") + "/__syncem/ping", { mode: "cors", cache: "no-store", signal: ctl.signal });
      if (!r.ok) return { url, ok: false };
      const body = await r.json();
      return { url, ok: true, ms: Math.round(performance.now() - start), node: body.node, cluster: body.cluster };
    } catch {
      return { url, ok: false };
    } finally {
      clearTimeout(timer);
    }
  }

  // measure probes every address twice (the first request also opens the
  // connection) and returns the answers that reached the expected node, fastest first.
  async function measure(addrs, nodeID) {
    const once = await Promise.all(addrs.map((a) => probe(a.url)));
    const live = addrs.filter((a, i) => once[i].ok && (!nodeID || once[i].node === nodeID));
    const twice = await Promise.all(live.map((a) => probe(a.url)));
    return live
      .map((a, i) => ({ ...a, ms: twice[i].ok ? twice[i].ms : Infinity }))
      .filter((a) => a.ms !== Infinity)
      .sort((a, b) => a.ms - b.ms);
  }

  // handoff moves the browser to another origin, keeping the login.
  async function handoff(target, next) {
    const to = origin(target);
    if (!to || to === location.origin) {
      location.href = next;
      return;
    }
    const r = await fetch("/api/handoff", { headers: { "X-Syncem": "1" }, cache: "no-store" });
    if (!r.ok) {
      location.href = to + "/login?next=" + encodeURIComponent(next);
      return;
    }
    const { token, remember } = await r.json();
    const frag = new URLSearchParams({ t: token, n: next });
    if (remember) frag.set("r", "1");
    location.href = to + "/__syncem/handoff#" + frag.toString();
  }

  const label = (kind) => KIND[kind] || i18n("ui.direct");

  return { probe, measure, handoff, origin, label };
})();
