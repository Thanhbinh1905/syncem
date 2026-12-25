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
  // Files are slow to write, so changes to items must not share a transaction with them.
  async function run(stores, mode, body, again = true) {
    try {
      const db = await open();
      return await new Promise((resolve, reject) => {
        const tx = db.transaction(stores, mode, { durability: "relaxed" });
        let result;
        tx.oncomplete = () => resolve(result);
        tx.onerror = tx.onabort = () => reject(tx.error || new Error("IndexedDB transaction failed"));
        body(...stores.map((name) => tx.objectStore(name)), (r) => (result = r));
      });
    } catch (err) {
      if (!again || err?.name === "QuotaExceededError") throw err;
      opening = null;
      return run(stores, mode, body, false);
    }
  }

  const add = (list) => run(["items"], "readwrite", (items) => list.forEach((it) => items.put(it)));

  // saveFile comes after add: list deletes files that have no item.
  const saveFile = (id, file) => run(["files"], "readwrite", (files) => files.put(file, id));

  const file = (id) => run(["files"], "readonly", (files, done) => {
    files.get(id).onsuccess = (e) => done(e.target.result);
  });

  const dropFile = (id) => run(["files"], "readwrite", (files) => files.delete(id));

  // update resolves with "taken" if another tab now owns the item.
  const update = (id, owner, changes) => run(["items"], "readwrite", (items, done) => {
    items.get(id).onsuccess = (e) => {
      const it = e.target.result;
      if (!it) return;
      if (it.owner !== owner) return done("taken");
      items.put({ ...it, ...changes });
    };
  });

  // IndexedDB may not get to a delete before the page closes. A dropped
  // upload must not come back, so its id is noted at once until the delete is done.
  const DROPPED = "syncem.uploads.dropped";
  const dropped = () => JSON.parse(localStorage.getItem(DROPPED) || "[]");
  function setDropped(ids) {
    if (ids.length) localStorage.setItem(DROPPED, JSON.stringify(ids));
    else localStorage.removeItem(DROPPED);
  }

  const remove = async (ids) => {
    setDropped([...new Set([...dropped(), ...ids])]);
    await run(["items"], "readwrite", (items) => ids.forEach((id) => items.delete(id)));
    await run(["files"], "readwrite", (files) => ids.forEach((id) => files.delete(id)));
    setDropped(dropped().filter((id) => !ids.includes(id)));
  };

  // claim makes owner responsible for the given items and resolves with them.
  const claim = (ids, owner) => run(["items"], "readwrite", (items, done) => {
    const mine = [];
    done(mine);
    ids.forEach((id) => (items.get(id).onsuccess = (e) => {
      if (!e.target.result) return;
      const it = { ...e.target.result, owner };
      items.put(it);
      mine.push(it);
    }));
  });

  // list resolves with the items of one user on one node; saved tells whether
  // the file is there too. prune deletes the rest: someone else signed in
  // here, or the items are too old.
  async function list(user, node, prune) {
    const [all, keys] = await run(["items", "files"], "readonly", (items, files, done) => {
      items.getAll().onsuccess = ({ target: { result } }) => {
        files.getAllKeys().onsuccess = (e) => done([result, new Set(e.target.result)]);
      };
    });
    const gone = new Set(dropped());
    const mine = all.filter((it) => !gone.has(it.id) && it.user === user && it.node === node && Date.now() - it.at < KEEP_MS);
    if (prune) {
      const keep = new Set(mine.map((it) => it.id));
      const stale = [...new Set([...all.map((it) => it.id), ...keys, ...gone])].filter((id) => !keep.has(id));
      if (stale.length) await remove(stale);
    }
    return mine.map((it) => ({ ...it, saved: keys.has(it.id) })).sort((a, b) => a.at - b.at || a.seq - b.seq);
  }

  return { add, saveFile, file, dropFile, update, remove, claim, list };
})();
