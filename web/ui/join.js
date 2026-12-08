(() => {
  const command = document.getElementById("join-command");
  const ready = document.getElementById("join-ready");
  const missing = document.getElementById("join-missing");
  const copied = document.getElementById("join-copied");
  function showCode() {
    const code = location.hash.slice(1);
    const valid = /^sj1\.[A-Za-z0-9_-]+$/.test(code);
    command.value = valid ? command.dataset.template.replace("{code}", code) : "";
    ready.hidden = !valid;
    missing.hidden = valid;
    copied.hidden = true;
  }
  showCode();
  addEventListener("hashchange", showCode);
  document.getElementById("join-copy").addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(command.value);
      copied.hidden = false;
    } catch {
      command.focus();
      command.select();
      copied.hidden = !document.execCommand("copy");
    }
  });
})();
