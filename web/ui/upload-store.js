"use strict";
// The upload queue kept in this browser, so leaving the page loses nothing.
// Records are in localStorage: they are written before the page can close, and
// read before it draws. Files are in IndexedDB, which can take seconds to open.
// Both also work on plain HTTP, but belong to one address of a node.
window.SyncemUploadStore = (() => {
  const PREFIX = "syncem.upload.";
  const KEEP_FILES_MS = 7 * 24 * 60 * 60 * 1000;
  const key = (id) => PREFIX + id;

  const get = (id) => JSON.parse(localStorage.getItem(key(id)));
  const put = (it) => localStorage.setItem(key(it.id), JSON.stringify(it));
  const all = () => Object.keys(localStorage).filter((k) => k.startsWith(PREFIX)).map((k) => get(k.slice(PREFIX.length)));
  const list = (user, node) => all()
    .filter((it) => it.user === user && it.node === node)
    .sort((a, b) => a.at - b.at || a.seq - b.seq);

  let opening = null;
  function open() {
    opening ||= new Promise((resolve, reject) => {
      const req = indexedDB.open("syncem.uploads", 1);
      req.onupgradeneeded = () => req.result.createObjectStore("files");
      req.onerror = () => reject(req.error);
      req.onsuccess = () => {
        req.result.onclose = () => (opening = null);
        resolve(req.result);
      };
    });
    opening.catch(() => (opening = null));
    return opening;
  }

  // run resolves with the result of the request that body returns, once the
  // transaction is on disk. iOS drops the database of a suspended page: the
  // second try reopens it.
  async function run(mode, body, again = true) {
    try {
      const db = await open();
      return await new Promise((resolve, reject) => {
        const tx = db.transaction("files", mode, { durability: "relaxed" });
        const req = body(tx.objectStore("files"));
        tx.oncomplete = () => resolve(req?.result);
        tx.onerror = tx.onabort = () => reject(tx.error || new Error("IndexedDB transaction failed"));
      });
    } catch (err) {
      if (!again || err?.name === "QuotaExceededError") throw err;
      opening = null;
      return run(mode, body, false);
    }
  }

  const saveFile = (id, file) => run("readwrite", (files) => files.put(file, id));
  const file = (id) => run("readonly", (files) => files.get(id));
  const dropFiles = (ids) => run("readwrite", (files) => ids.forEach((id) => files.delete(id)));

  function remove(ids) {
    ids.forEach((id) => localStorage.removeItem(key(id)));
    return dropFiles(ids);
  }

  // prune deletes files that are old or belong to someone else who used this
  // browser. Their records stay, so their owner is told what was not sent.
  async function prune(user, node) {
    const ids = await run("readonly", (files) => files.getAllKeys());
    const mine = new Set(list(user, node).filter((it) => Date.now() - it.at < KEEP_FILES_MS).map((it) => it.id));
    const stale = ids.filter((id) => !mine.has(id));
    if (stale.length) await dropFiles(stale);
  }

  return { key, get, put, list, saveFile, file, dropFiles, remove, prune };
})();
