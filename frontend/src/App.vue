<script setup>
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { Events } from "@wailsio/runtime";
import { AppReady } from "@events";

import { SUPPORTED_LOCALES, setLocale } from "@/locales";
import { useAppStore } from "@/stores/app";
import { useColumnsStore } from "@/stores/columns";
import { useLibraryStore } from "@/stores/library";
import { useMatchStore } from "@/stores/match";
import { useSettingsStore } from "@/stores/settings";
import { useToastStore } from "@/stores/toast";

const { t, locale } = useI18n();
const appStore = useAppStore();
const columns = useColumnsStore();
const library = useLibraryStore();
const settings = useSettingsStore();
const match = useMatchStore();
const toast = useToastStore();

const info = computed(() => appStore.info);
// 主题以后端设置为准；首帧设置还没到，先用 document 上的初值避免闪烁。
const theme = computed(() => settings.resolvedTheme || document.documentElement.dataset.theme || "light");

const task = computed(() => library.task);
const progress = computed(() => {
  const tk = task.value;
  if (!tk || !tk.total) return 0;
  return Math.min(100, Math.round((tk.done / tk.total) * 100));
});

let unsubscribeReady = null;

async function changeLocale(code) {
  // 设置还没加载完时先只切界面，用户能看到即时反馈；
  // 落盘由设置页或下次交互补上。
  setLocale(code);
  locale.value = code;
  await settings.setLocale(code);
}

async function toggleTheme() {
  const next = theme.value === "dark" ? "light" : "dark";
  document.documentElement.dataset.theme = next;
  await settings.setTheme(next);
}

onMounted(async () => {
  // 缓存里存的是"上次实际使用的主题"，用来避免深色模式下首帧白屏；
  // 真正的偏好仍以 settings.jsonc 为准，加载后会被覆盖。
  const cached = localStorage.getItem("melotag.theme");
  if (cached) document.documentElement.dataset.theme = cached;

  settings.bindEvents();
  try {
    await settings.load();
    if (settings.value?.ui?.locale) locale.value = settings.value.ui.locale;
    localStorage.setItem("melotag.theme", settings.resolvedTheme);
    // 列布局存在设置里，设置加载完成后再同步一次，
    // 避免曲库页先按默认值渲染、随后突然跳变。
    columns.syncFromSettings();
  } catch {
    // 设置读取失败不影响主流程，界面按默认主题与语言继续。
  }

  // app:ready 只在窗口就绪后发一次，订阅早于事件就会漏；这里同时用
  // 主动拉取兜底，两条路径都能拿到信息，界面不会因为时序而空白。
  unsubscribeReady = Events.On(AppReady, (event) => {
    const payload = event?.data ?? event;
    if (payload && !appStore.info) appStore.info = payload;
  });
  try {
    await appStore.loadInfo();
  } catch {
    // 错误已记录在 appStore.error，顶栏保持默认值即可。
  }
});
</script>

<template>
  <div class="shell">
    <header class="topbar">
      <div class="brand">
        <div class="brand-text">
          <span class="brand-name">{{ t("app.name") }}</span>
          <span class="brand-tagline">{{ t("app.tagline") }}</span>
        </div>
        <span class="badge">v{{ info?.version || "0.1.0" }}</span>
      </div>

      <nav class="nav">
        <RouterLink to="/library" class="nav-item">{{ t("nav.library") }}</RouterLink>
        <RouterLink to="/match" class="nav-item">
          {{ t("nav.match") }}
          <span v-if="match.queueRemaining" class="nav-count">{{ match.queueRemaining }}</span>
        </RouterLink>
        <RouterLink to="/history" class="nav-item">{{ t("nav.history") }}</RouterLink>
        <RouterLink to="/settings" class="nav-item">{{ t("nav.settings") }}</RouterLink>
      </nav>

      <div class="topbar-actions">
        <label class="select-wrap" :title="t('lang.label')">
          <select :value="locale" class="select" @change="changeLocale($event.target.value)">
            <option v-for="item in SUPPORTED_LOCALES" :key="item.code" :value="item.code">
              {{ item.label }}
            </option>
          </select>
        </label>
        <button class="icon-button" :title="t('theme.toggle')" @click="toggleTheme">
          {{ theme === "dark" ? t("theme.dark") : t("theme.light") }}
        </button>
      </div>
    </header>

    <main class="content">
      <RouterView />
    </main>

    <div class="toast-layer" aria-live="polite">
      <div
        v-for="item in toast.items"
        :key="item.id"
        class="toast"
        :class="`toast-${item.kind}`"
        @click="toast.dismiss(item.id)"
      >
        <span class="toast-mark"></span>
        <span class="toast-text">{{ item.message }}</span>
      </div>
    </div>

    <footer class="statusbar">
      <span class="status-left">
        <span class="dot" :class="task ? 'dot-busy' : 'dot-ok'"></span>
        <span v-if="toast.last" class="last-toast" :class="`toast-${toast.last.kind}`" :title="toast.last.message">
          {{ toast.last.message }}
        </span>
        <span v-if="task" class="task">
          <span class="task-kind">{{ task.kind }}</span>
          <span class="task-count">{{ task.done }} / {{ task.total }}</span>
          <span class="progress"><span class="progress-fill" :style="{ width: `${progress}%` }"></span></span>
          <span v-if="task.current" class="task-current" :title="task.current">{{ task.current }}</span>
        </span>
        <span v-else>{{ t("footer.ready") }}</span>
      </span>

      <span class="status-mid">
        <span>{{ t("lib.total", { n: library.stats.total }) }}</span>
        <span class="sep">/</span>
        <span>{{ t("lib.probed", { n: library.stats.probed }) }}</span>
        <span v-if="library.stats.dirtyCount" class="sep">/</span>
        <span v-if="library.stats.dirtyCount" class="dirty">
          {{ t("lib.dirty", { n: library.stats.dirtyCount }) }}
        </span>
        <span v-if="library.selected.length" class="sep">/</span>
        <span v-if="library.selected.length">{{ t("lib.selected", { n: library.selected.length }) }}</span>
      </span>

      <span class="status-right">
        <span>{{ info?.platform || t("meta.unknown") }}</span>
        <span class="sep">/</span>
        <span>{{ info?.arch || t("meta.unknown") }}</span>
        <span class="sep">/</span>
        <span class="mono" :title="info?.paths?.data">{{ info?.paths?.data || t("meta.unknown") }}</span>
      </span>
    </footer>
  </div>
</template>

<style scoped>
.shell {
  display: grid;
  grid-template-rows: auto 1fr auto;
  height: 100%;
  min-height: 0;
}

.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 10px 18px;
  background: var(--surface);
  border-bottom: 1px solid var(--border);
}

.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.brand-text {
  display: flex;
  flex-direction: column;
  line-height: 1.25;
  min-width: 0;
}

.brand-name {
  font-weight: 600;
  font-size: 15px;
}

.brand-tagline {
  color: var(--text-3);
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.nav {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 1;
  margin-left: 10px;
}

.nav-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 12px;
  border-radius: var(--radius-sm);
  color: var(--text-2);
  font-size: 13px;
  text-decoration: none;
}

.nav-item:hover {
  background: var(--surface-2);
  color: var(--text);
}

.nav-item.router-link-active {
  background: var(--accent-soft);
  color: var(--accent);
}

.nav-count {
  min-width: 16px;
  padding: 0 4px;
  border-radius: 999px;
  background: var(--accent);
  color: #fff;
  font-size: 10px;
  line-height: 16px;
  text-align: center;
}

.badge {
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--surface-2);
  color: var(--text-2);
  font-size: 11px;
  border: 1px solid var(--border);
}

.topbar-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.select-wrap {
  display: inline-flex;
}

.select {
  appearance: none;
  padding: 6px 26px 6px 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface) url("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' width='10' height='6'><path d='M0 0l5 6 5-6z' fill='%238a929c'/></svg>") no-repeat right 9px center;
  color: var(--text);
  font-size: 13px;
}

.icon-button {
  padding: 6px 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text-2);
  font-size: 13px;
}

.icon-button:hover {
  border-color: var(--border-strong);
  color: var(--text);
}

.content {
  min-height: 0;
  overflow: hidden;
}

.toast-layer {
  position: fixed;
  right: 18px;
  bottom: 42px;
  z-index: 100;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
  pointer-events: none;
}

.toast {
  display: inline-flex;
  align-items: flex-start;
  gap: 8px;
  max-width: 380px;
  padding: 9px 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.15);
  font-size: 12px;
  line-height: 1.5;
  cursor: pointer;
  pointer-events: auto;
  animation: toast-in 0.18s ease-out;
}

.toast-mark {
  width: 6px;
  height: 6px;
  margin-top: 5px;
  border-radius: 50%;
  background: var(--text-3);
  flex: none;
}

.toast.ok .toast-mark { background: var(--ok); }
.toast.error .toast-mark { background: var(--danger); }
.toast.info .toast-mark { background: var(--accent); }

.toast-text {
  overflow-wrap: anywhere;
}

.last-toast {
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-2);
}

.last-toast.toast-error { color: var(--danger); }
.last-toast.toast-ok { color: var(--ok); }

@keyframes toast-in {
  from { opacity: 0; transform: translateY(6px); }
  to { opacity: 1; transform: translateY(0); }
}

.statusbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 5px 14px;
  background: var(--surface);
  border-top: 1px solid var(--border);
  color: var(--text-3);
  font-size: 12px;
  min-height: 28px;
}

.status-left,
.status-mid,
.status-right {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.status-mid {
  flex: 1;
  justify-content: center;
}

.task {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.task-kind {
  text-transform: uppercase;
  font-size: 10px;
  letter-spacing: 0.04em;
  color: var(--text-2);
}

.task-count {
  font-family: "Cascadia Mono", "Consolas", monospace;
}

.progress {
  width: 120px;
  height: 4px;
  border-radius: 999px;
  background: var(--surface-2);
  overflow: hidden;
  border: 1px solid var(--border);
}

.progress-fill {
  display: block;
  height: 100%;
  background: var(--accent);
  transition: width 0.2s linear;
}

.task-current {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--text-3);
  flex: none;
}

.dot-ok {
  background: var(--ok);
}

.dot-busy {
  background: var(--accent);
}

.dirty {
  color: var(--warn);
}

.status-right .mono {
  max-width: 320px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 12px;
}

.sep {
  opacity: 0.5;
}
</style>
