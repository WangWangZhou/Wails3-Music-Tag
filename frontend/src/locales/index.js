import { createI18n } from "vue-i18n";
import zhCN from "./zh-CN.js";
import jaJP from "./ja-JP.js";
import enUS from "./en-US.js";

// 语言列表即界面可选集合，新增语言时同步补充 messages 与语言包文件。
export const SUPPORTED_LOCALES = [
  { code: "zh-CN", label: "简体中文" },
  { code: "ja-JP", label: "日本語" },
  { code: "en-US", label: "English" },
];

const LOCALE_KEY = "melotag.locale";

function detectLocale() {
  const raw = String(navigator.language || "zh-CN").toLowerCase();
  if (raw.startsWith("ja")) return "ja-JP";
  if (raw.startsWith("zh")) return "zh-CN";
  return "en-US";
}

function initialLocale() {
  const saved = localStorage.getItem(LOCALE_KEY);
  if (saved && SUPPORTED_LOCALES.some((item) => item.code === saved)) {
    return saved;
  }
  return detectLocale();
}

const i18n = createI18n({
  legacy: false,
  locale: initialLocale(),
  fallbackLocale: "en-US",
  messages: {
    "zh-CN": zhCN,
    "ja-JP": jaJP,
    "en-US": enUS,
  },
});

// 切换语言后立即生效并持久化，不需要重启应用。
export function setLocale(code) {
  i18n.global.locale.value = code;
  localStorage.setItem(LOCALE_KEY, code);
  document.documentElement.lang = code;
}

document.documentElement.lang = i18n.global.locale.value;

export default i18n;
