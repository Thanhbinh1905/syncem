"use strict";
// The upload queue kept in this browser, so leaving the page loses nothing.
// IndexedDB also works on plain HTTP, but belongs to one address of a node.
window.SyncemUploadStore = (() => {
  const KEEP_MS = 7 * 24 * 60 * 60 * 1000;
  let opening = null;

  function open() {
    opening ||= new Promise((resolve, reject) => {
      const req = indexedDB.open("syncem.uploads", 1);
      req.onupgradeneeded = () => {
        req.result.createObjectStore("items", { keyPath: "id" });
        req.result.createObjectStore("files");
      };
      req.onerror = () => reject(req.error);
      req.onsuccess = () => {
        req.result.onclose = () => (opening = null);
        resolve(req.result);
      };
    });
    opening.catch(() => (opening = null));
    return opening;
  }

  // run resolves with what body passes to its callback once the transaction
  // is on disk. iOS drops the database of a suspended page: the second try reopens it.
  async function run(mode, body, again = true) {
    try {
      const db = await open();
      return await new Promise((resolve, reject) => {
        const tx = db.transaction(["items", "files"], mode, { durability: "relaxed" });
        let result;
        tx.oncomplete = () => resolve(result);
        tx.onerror = tx.onabort = () => reject(tx.error || new Error("IndexedDB transaction failed"));
        body(tx.objectStore("items"), tx.objectStore("files"), (r) => (result = r));
      });
    } catch (err) {
      if (!again || err?.name === "QuotaExceededError") throw err;
      opening = null;
      return run(mode, body, false);
    }
  }

  const add = (list) => run("readwrite", (items) => list.forEach((it) => items.put(it)));

  // saveFile stores the file of an item that is still waiting to be sent.
  const saveFile = (id, file) => run("readwrite", (items, files) => {
    items.get(id).onsuccess = (e) => {
      const it = e.target.result;
      if (!it || it.state === "done") return;
      files.put(file, id);
      items.put({ ...it, saved: true });
    };
  });

  const file = (id) => run("readonly", (_, files, done) => {
    files.get(id).onsuccess = (e) => done(e.target.result);
  });

  // update resolves with false if another tab has taken over or finished the item.
  const update = (id, owner, changes) => run("readwrite", (items, files, done) => {
    items.get(id).onsuccess = (e) => {
      const it = e.target.result;
      if (it?.owner !== owner) return done(false);
      items.put({ ...it, ...changes });
      if (changes.state === "done") files.delete(id);
      done(true);
    };
  });

  const remove = (ids) => run("readwrite", (items, files) => ids.forEach((id) => {
    items.delete(id);
    files.delete(id);
  }));

  // claim makes owner responsible for the given items and resolves with them.
  const claim = (ids, owner) => run("readwrite", (items, _, done) => {
    const mine = [];
    done(mine);
    ids.forEach((id) => (items.get(id).onsuccess = (e) => {
      if (!e.target.result) return;
      const it = { ...e.target.result, owner };
      items.put(it);
      mine.push(it);
    }));
  });

  // list resolves with the items of one user on one node and deletes the rest:
  // someone else signed in here, or the items are too old.
  async function list(user, node) {
    const all = await run("readonly", (items, _, done) => {
      items.getAll().onsuccess = (e) => done(e.target.result);
    });
    const keep = (it) => it.user === user && it.node === node && Date.now() - it.at < KEEP_MS;
    const stale = all.filter((it) => !keep(it));
    if (stale.length) await remove(stale.map((it) => it.id));
    return all.filter(keep).sort((a, b) => a.at - b.at || a.seq - b.seq);
  }

  return { add, saveFile, file, update, remove, claim, list };
})();
