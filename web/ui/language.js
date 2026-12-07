"use strict";

const catalog = JSON.parse(document.getElementById("language-catalog").textContent);
const lang = document.documentElement.lang;
if (!document.cookie.split(";").some((cookie) => cookie.trim().startsWith("syncem_lang="))) {
  document.cookie = `syncem_lang=${lang}; Path=/; Max-Age=31536000; SameSite=Lax${location.protocol === "https:" ? "; Secure" : ""}`;
}
window.i18n = (key, params = {}) => {
  const messages = catalog[lang] || catalog.en;
  const message = messages[key];
  if (message === undefined) throw new Error(`Missing ${lang} catalog entry: ${key}`);
  return message.replace(/\{(\w+)\}/g, (_, name) => String(params[name] ?? ""));
};
document.querySelectorAll("[data-i18n]").forEach((element) => {
  element.textContent = i18n(element.dataset.i18n);
});
document.querySelectorAll("[data-i18n-attr]").forEach((element) => {
  for (const [attr, key] of Object.entries(JSON.parse(element.dataset.i18nAttr))) element.setAttribute(attr, i18n(key));
});
document.querySelectorAll("[data-lang-switch] [data-lang]").forEach((button) => {
  const to = button.dataset.lang;
  const here = to === lang;
  const name = to === "vi" ? (here ? "lang.vietnamese" : "lang.switchToVietnamese") : here ? "lang.english" : "lang.switchToEnglish";
  button.setAttribute("aria-pressed", here);
  button.setAttribute("aria-label", i18n(name));
  if (here) return;
  button.addEventListener("click", () => {
    document.cookie = `syncem_lang=${to}; Path=/; Max-Age=31536000; SameSite=Lax${location.protocol === "https:" ? "; Secure" : ""}`;
    location.reload();
  });
});
