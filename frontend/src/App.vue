<script setup>
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute } from "vue-router";
import { Events } from "@wailsio/runtime";
import { AppReady } from "@events";

import { useAppStore } from "@/stores/app";
import { useColumnsStore } from "@/stores/columns";
import { useLibraryStore } from "@/stores/library";
import { useSettingsStore } from "@/stores/settings";
import { useToastStore } from "@/stores/toast";

const { t, locale } = useI18n();
const route = useRoute();
const appStore = useAppStore();
const columns = useColumnsStore();
const library = useLibraryStore();
const settings = useSettingsStore();
const toast = useToastStore();

const info = computed(() => appStore.info);

const task = computed(() => library.task);
const progress = computed(() => {
  const tk = task.value;
  if (!tk || !tk.total) return 0;
  return Math.min(100, Math.round((tk.done / tk.total) * 100));
});

// 只显示"当前这首歌"的歌词信息：lyricsFor 对不上说明 store 里存的是别的歌，
// 这时候把字数显示出来会误导。
const lyricsInfo = computed(() => {
  if (!library.lyrics || library.lyricsFor !== library.activeId) return null;
  const text = library.lyrics.text ?? "";
  if (!text) return null;
  return { chars: text.length, staged: Boolean(library.lyrics.staged) };
});

let unsubscribeReady = null;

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
    <main class="content">
      <RouterView v-slot="{ Component }">
        <component :is="Component" :key="route.fullPath" />
      </RouterView>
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

        <!-- 歌词字数与"待落盘"标记：原来挂在歌词页顶部，随面板一起消失了，
             挪到这里反而随时可见，不必切到歌词页才知道。 -->
        <span v-if="lyricsInfo" class="sep">/</span>
        <span v-if="lyricsInfo">{{ t("footer.lyricsChars", { n: lyricsInfo.chars }) }}</span>
        <span v-if="lyricsInfo?.staged" class="unsaved">{{ t("footer.unsaved") }}</span>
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
  grid-template-rows: 1fr auto;
  height: 100%;
  min-height: 0;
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
  /* 多了一项歌词字数后，窄窗口会把中文挤成两行、把状态栏撑高。 */
  overflow: hidden;
}

.status-mid > span {
  white-space: nowrap;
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

.unsaved {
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
