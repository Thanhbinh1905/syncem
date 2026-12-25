"use strict";
// Finding the fastest way to a node, and carrying the login to another origin.
// Shared by every page.
window.SyncemPaths = (() => {
  const KIND = document.documentElement.lang === "en"
    ? { tailscale: "Tailscale", funnel: "Tailscale Funnel", domain: "Domain", relay: i18n("ui.relay"), extra: "Direct" }
    : { tailscale: "Tailscale", funnel: "Tailscale Funnel", domain: i18n("ui.domain"), relay: i18n("ui.relay"), extra: i18n("ui.direct") };

  const origin = (u) => { try { return new URL(u).origin; } catch { return ""; } };

  // probe asks a node's ping endpoint and times the round trip.
  async function probe(url, signal, timeout = 2500) {
    const ctl = new AbortController();
    const stop = () => ctl.abort();
    signal?.addEventListener("abort", stop);
    const timer = setTimeout(stop, timeout);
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
      signal?.removeEventListener("abort", stop);
    }
  }

  const pause = (ms) => new Promise((ok) => setTimeout(ok, ms));

  // check follows one address on its own and reports each change of its state:
  // "checking", then "unreachable", "wrong" (another node answered) or "ok"
  // with ms. A failed first request is tried once more; an answer is timed
  // again, since the first request also opened the connection.
  async function check(addr, nodeID, signal, report) {
    let r = await probe(addr.url, signal);
    if (!r.ok && !signal.aborted) {
      await pause(400);
      if (!signal.aborted) r = await probe(addr.url, signal);
    }
    if (signal.aborted) return;
    if (!r.ok) return report({ status: "unreachable" });
    if (nodeID && r.node !== nodeID) return report({ status: "wrong" });
    report({ status: "ok", ms: r.ms });
    const again = await probe(addr.url, signal);
    if (again.ok && again.node === r.node && !signal.aborted) report({ status: "ok", ms: again.ms });
  }

  const ranked = (states) => states.filter((s) => s.status === "ok").sort((a, b) => a.ms - b.ms);

  // watch checks every address independently. onChange(states) runs whenever
  // one of them changes; first resolves with the first address that answers as
  // nodeID ("" accepts any node), or null; done resolves with the answers,
  // fastest first, once every address has settled.
  function watch(addrs, nodeID, onChange) {
    const ctl = new AbortController();
    const states = addrs.map((a) => ({ ...a, status: "checking", ms: undefined }));
    let found, settled;
    const first = new Promise((ok) => (found = ok));
    const done = new Promise((ok) => (settled = ok));
    let left = states.length;
    const finish = () => {
      if (--left > 0) return;
      found(null);
      settled(ranked(states));
    };
    states.forEach((s) => {
      check(s, nodeID, ctl.signal, (change) => {
        Object.assign(s, change);
        if (s.status === "ok") found(s);
        onChange?.(states);
      }).finally(finish);
    });
    if (!states.length) {
      found(null);
      settled([]);
    }
    return { states, first, done, stop: () => ctl.abort() };
  }

  // fastest returns the quickest address that has answered so far.
  const fastest = (states) => ranked(states)[0];

  // says describes an address's state for its status line.
  function says(state, best) {
    if (state.status === "ok") return i18n(best ? "paths.fastest" : "paths.ms", { ms: state.ms });
    if (state.status === "unreachable") return i18n("paths.unreachable");
    if (state.status === "wrong") return i18n("paths.wrongNode");
    return i18n("paths.checking");
  }

  // measure resolves with the addresses that answered as nodeID, fastest first.
  const measure = (addrs, nodeID) => watch(addrs, nodeID).done;

  // reach resolves with the first address that answers as nodeID, or null.
  const reach = (addrs, nodeID) => watch(addrs, nodeID).first;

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

  // signOut ends the session, on every node if the control can be told.
  async function signOut() {
    // keepalive: a poll that finds the session gone may leave the page first.
    const r = await fetch("/api/session", { method: "DELETE", headers: { "X-Syncem": "1" }, keepalive: true });
    if (!r.ok && r.status !== 502) throw new Error(`${r.status} ${r.statusText}`);
    location.href = r.ok ? "/login" : "/login?logout-partial";
  }

  const label = (kind) => KIND[kind] || i18n("ui.direct");

  const isPublic = (kind) => kind === "relay" || kind === "domain" || kind === "funnel";
  const loopback = (url) => /^(localhost|127\.|\[::1\]$)/i.test(new URL(url).hostname);
  const rank = (a) => isPublic(a.kind) ? 0 : a.kind === "tailscale" ? 1 : loopback(a.url) ? 4 : a.url.startsWith("https:") ? 2 : 3;

  function connectionAddrs(node, currentOrigin) {
    const addrs = (node?.addrs || []).filter((a) => /^https?:/.test(origin(a.url)));
    if (node?.self && !addrs.some((a) => origin(a.url) === currentOrigin)) {
      addrs.push({ url: currentOrigin, kind: "current" });
    }
    return addrs.sort((a, b) => rank(a) - rank(b));
  }

  function connectionNode(nodes, currentOrigin) {
    const preferred = [...nodes].sort((a, b) => Number(b.self) - Number(a.self));
    return preferred.find((n) => connectionAddrs(n, currentOrigin).some((a) => isPublic(a.kind)))
      || preferred.find((n) => connectionAddrs(n, currentOrigin).length) || preferred[0];
  }

  return { probe, watch, fastest, says, measure, reach, handoff, signOut, origin, label, isPublic, connectionAddrs, connectionNode };
})();
