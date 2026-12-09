"use strict";

const catalog = JSON.parse(document.getElementById("language-catalog").textContent);
const lang = document.documentElement.lang;
const storeLanguage = (code) => {
  document.cookie = `syncem_lang=${code}; Path=/; Max-Age=31536000; SameSite=Lax${location.protocol === "https:" ? "; Secure" : ""}`;
};
if (!document.cookie.split(";").some((cookie) => cookie.trim().startsWith("syncem_lang="))) storeLanguage(lang);
window.i18n = (key, params = {}) => {
  const messages = catalog[lang] || catalog.en;
  const message = messages[key];
  if (message === undefined) throw new Error(`Missing ${lang} catalog entry: ${key}`);
  return message.replace(/\{(\w+)\}/g, (_, name) => String(params[name] ?? ""));
};
// i18nCount picks key.one for a count of 1 and key.other otherwise.
window.i18nCount = (key, count, params = {}) => i18n(`${key}.${count === 1 ? "one" : "other"}`, { count, ...params });
window.SyncemLanguage = {
  current: lang,
  list: Object.keys(catalog).map((code) => ({ code, name: catalog[code]["lang.name"] })),
  use(code) {
    storeLanguage(code);
    location.reload();
  },
};
document.querySelectorAll("[data-i18n]").forEach((element) => {
  element.textContent = i18n(element.dataset.i18n);
});
document.querySelectorAll("[data-i18n-attr]").forEach((element) => {
  for (const [attr, key] of Object.entries(JSON.parse(element.dataset.i18nAttr))) element.setAttribute(attr, i18n(key));
});
document.querySelectorAll("[data-lang-switch]").forEach((group) => {
  for (const { code, name } of SyncemLanguage.list) {
    const button = document.createElement("button");
    button.type = "button";
    button.lang = code;
    button.dataset.lang = code;
    button.textContent = code.toUpperCase();
    button.setAttribute("aria-label", name);
    button.setAttribute("aria-pressed", code === lang);
    if (code !== lang) button.addEventListener("click", () => SyncemLanguage.use(code));
    group.append(button);
  }
});
