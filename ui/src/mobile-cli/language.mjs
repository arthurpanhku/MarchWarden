import { setMessages, translate } from "../message-catalog.mjs";
import { localizeBackendMessage } from "../backend-message.mjs";

export const mobileLocale = typeof location !== "undefined" && location.pathname === "/" &&
  navigator.userAgent.endsWith(" WardenMobile/1 WardenLocale/en") ? "en" : "zh-CN";

if (mobileLocale === "en") {
  const [{ default: desktopEnglish }, { default: mobileEnglish }] = await Promise.all([
    import("../locales/en.json", { with: { type: "json" } }),
    import("./en.json", { with: { type: "json" } }),
  ]);
  setMessages({ ...desktopEnglish, ...mobileEnglish });
  document.documentElement.lang = mobileLocale;
}

export const mobileText = translate;

export function mobileBackendText(message) {
  return mobileLocale === "en" ? localizeBackendMessage(message, mobileText) : message;
}
