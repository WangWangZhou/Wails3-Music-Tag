<script setup>
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { Events } from "@wailsio/runtime";
import { AppReady } from "@events";

import LibraryView from "@/views/LibraryView.vue";
import { SUPPORTED_LOCALES, setLocale } from "@/locales";
import { useAppStore } from "@/stores/app";
import { useLibraryStore } from "@/stores/library";

const { t, locale } = useI18n();
const appStore = useAppStore();
const library = useLibraryStore();

const info = computed(() => appStore.info);
const theme = ref(document.documentElement.dataset.theme || "light");

const task = computed(() => library.task);
const progress = computed(() => {
  const tk = task.value;
  if (!tk || !tk.total) return 0;
  return Math.min(100, Math.round((tk.done / tk.total) * 100));
});

let unsubscribeReady = null;

function changeLocale(code) {
  setLocale(code);
  locale.value = code;
}

function toggleTheme() {
  const next = theme.value === "dark" ? "light" : "dark";
  theme.value = next;
  document.documentElement.dataset.theme = next;
  localStorage.setItem("melotag.theme", next);
}

onMounted(async () => {
  const savedTheme = localStorage.getItem("melotag.theme");
  if (savedTheme) {
    theme.value = savedTheme;
    document.documentElement.dataset.theme = savedTheme;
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
        <img class="brand-icon" src="/app-icon.svg" alt="" />
        <div class="brand-text">
          <span class="brand-name">{{ t("app.name") }}</span>
          <span class="brand-tagline">{{ t("app.tagline") }}</span>
        </div>
        <span class="badge">v{{ info?.version || "0.1.0" }}</span>
      </div>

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
      <LibraryView />
    </main>

    <footer class="statusbar">
      <span class="status-left">
        <span class="dot" :class="task ? 'dot-busy' : 'dot-ok'"></span>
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

.brand-icon {
  width: 26px;
  height: 26px;
  border-radius: 8px;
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
