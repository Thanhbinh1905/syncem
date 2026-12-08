"use strict";

(() => {
  const $ = (selector, root = document) => root.querySelector(selector);
  const data = JSON.parse(new TextDecoder().decode(Uint8Array.from(atob($("#device-data").content.textContent.trim()), (ch) => ch.charCodeAt(0))));
  const lookup = $("#lookup");
  const approve = $("#approve");
  const scopes = $("#scopes");
  const error = $("#error");
  const add = $("#add-scope");
  let request;
  let busy = false;

  $("#account").textContent = i18n("device.account", { name: data.account });
  $("#no-nodes").hidden = data.nodes.length > 0;
  add.disabled = !data.nodes.length;

  async function post(action, body) {
    const result = await fetch(`/api/device/${action}`, {
      method: "POST", headers: { "Content-Type": "application/json", "X-Syncem": "1" }, body: JSON.stringify(body),
    });
    if (result.status === 401) {
      location.reload();
      throw new Error(i18n("device.networkError"));
    }
    if (result.status === 204) return;
    const json = await result.json();
    if (!result.ok) throw new Error(json.error);
    return json;
  }

  async function run(button, action) {
    if (busy) return;
    busy = button.disabled = true;
    error.hidden = true;
    try {
      await action();
    } catch (err) {
      error.textContent = err instanceof TypeError || err instanceof SyntaxError ? i18n("device.networkError") : err.message;
      error.hidden = false;
    } finally {
      busy = button.disabled = false;
    }
  }

  const codeInput = lookup.elements.namedItem("code");
  const review = () => run($("button", lookup), async () => {
    request = await post("review", { code: codeInput.value });
    const url = new URL(location.href);
    url.searchParams.set("code", request.code);
    history.replaceState(null, "", url);
    $("#code").textContent = request.code;
    $("#client").textContent = request.name || i18n("device.unnamed");
    const expires = new Date(request.expires * 1000);
    $("#expires").dateTime = expires.toISOString();
    $("#expires").textContent = expires.toLocaleTimeString(document.documentElement.lang, { hour: "numeric", minute: "2-digit" });
    lookup.hidden = true;
    approve.hidden = false;
    $("input[name=mode]", approve).focus();
  });
  lookup.addEventListener("submit", (event) => { event.preventDefault(); review(); });
  const code = new URLSearchParams(location.search).get("code");
  if (code) {
    codeInput.value = code;
    review();
  }

  add.addEventListener("click", () => {
    if (scopes.children.length >= 32) return;
    const row = $("#scope-row").content.firstElementChild.cloneNode(true);
    const node = $("[name=node]", row);
    node.add(new Option(i18n("device.chooseNode"), "", true, true));
    for (const n of data.nodes) node.add(new Option(n.name, n.id));
    $("button", row).addEventListener("click", () => { row.remove(); add.focus(); });
    bindFolders(row, node);
    scopes.append(row);
    node.focus();
  });

  let lastFolderList = 0;
  function bindFolders(row, node) {
    const input = $("[name=path]", row);
    const list = $("datalist", row);
    list.id = `device-folders-${++lastFolderList}`;
    input.setAttribute("list", list.id);
    let timer, revision = 0;
    const update = () => {
      const current = ++revision;
      clearTimeout(timer);
      list.replaceChildren();
      if (!node.value) return;
      timer = setTimeout(async () => {
        try {
          const query = new URLSearchParams({ node: node.value, path: input.value.trim() || "/" });
          const res = await fetch(`/api/me/token-folders?${query}`);
          if (!res.ok) return;
          const { folders } = await res.json();
          if (current === revision) list.replaceChildren(...folders.map((path) => new Option(path)));
        } catch {
          return;
        }
      }, 150);
    };
    node.addEventListener("change", update);
    input.addEventListener("input", update);
  }

  const mode = approve.elements.namedItem("mode");
  const password = approve.elements.namedItem("password");
  approve.addEventListener("change", () => {
    const full = mode.value === "full";
    $("#full").hidden = !full;
    $("#scoped").hidden = full;
    scopes.querySelectorAll("select, input").forEach((el) => { el.disabled = full; });
    password.disabled = !full;
    password.required = full;
    if (!full) password.value = "";
  });

  const decide = (button, selected) => run(button, async () => {
    const body = { code: request.code, mode: selected };
    if (selected === "scoped") {
      body.scopes = Array.from(scopes.children, (row) => ({ node_id: $("[name=node]", row).value, path: $("[name=path]", row).value.trim(), access: $("[name=access]", row).value }));
      if (!body.scopes.length) throw new Error(i18n("device.pickFolder"));
    }
    if (selected === "full") body.password = password.value;
    await post("decision", body);
    password.value = "";
    approve.hidden = true;
    $("#done").hidden = false;
    const result = $("#result");
    result.textContent = i18n(selected === "deny" ? "device.denied" : "device.approved");
    result.focus();
    history.replaceState(null, "", location.pathname);
  });
  approve.addEventListener("submit", (event) => { event.preventDefault(); decide(event.submitter, mode.value); });
  $("#deny").addEventListener("click", (event) => decide(event.currentTarget, "deny"));
})();
