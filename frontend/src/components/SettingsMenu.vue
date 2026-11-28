<script setup>
// 顶栏取消后，导航与语言/主题都收进这个菜单。
// 放在工具栏最右侧而不是常驻一排按钮：这些入口一天用不到几次，
// 却要占掉一整行高度，得不偿失。
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

import IconButton from "@/components/IconButton.vue";
import { SUPPORTED_LOCALES, setLocale } from "@/locales";
import { useAppStore } from "@/stores/app";
import { useMatchStore } from "@/stores/match";
import { useSettingsStore } from "@/stores/settings";

const { t, locale } = useI18n();
const router = useRouter();
const route = useRoute();
const settings = useSettingsStore();
const match = useMatchStore();
const appStore = useAppStore();

const open = ref(false);
const trigger = ref(null);
const panel = ref(null);
const pos = ref({ top: 0, right: 0 });

const version = computed(() => appStore.info?.version || "");
const theme = computed(() => settings.resolvedTheme || "light");
const queueCount = computed(() => match.queueRemaining);

// 面板挂在 body 上，用视口坐标定位：放进工具栏会被 overflow 裁掉。
function place() {
  const el = trigger.value?.$el ?? trigger.value;
  const rect = el?.getBoundingClientRect?.();
  if (!rect) return;
  pos.value = {
    top: rect.bottom + 6,
    right: Math.max(8, window.innerWidth - rect.right),
  };
}

function show() {
  place();
  open.value = true;
}

function close() {
  open.value = false;
}

function toggle() {
  if (open.value) close();
  else show();
}

function go(path) {
  close();
  if (route.path !== path) router.push(path);
}

async function changeLocale(code) {
  setLocale(code);
  locale.value = code;
  await settings.setLocale(code);
}

async function toggleTheme() {
  const next = theme.value === "dark" ? "light" : "dark";
  // 先改 DOM 再落盘：等后端往返才变色会让人以为点了没反应。
  document.documentElement.dataset.theme = next;
  await settings.setTheme(next);
}

function onDocPointerDown(event) {
  if (!open.value) return;
  const el = trigger.value?.$el ?? trigger.value;
  if (panel.value?.contains(event.target) || el?.contains?.(event.target)) return;
  close();
}

function onKeydown(event) {
  if (event.key === "Escape") close();
}

onMounted(() => {
  document.addEventListener("mousedown", onDocPointerDown);
  document.addEventListener("keydown", onKeydown);
  // 窗口尺寸变了，面板的锚点坐标就失效了，直接关掉比错位更省事。
  window.addEventListener("resize", close);
});

onBeforeUnmount(() => {
  document.removeEventListener("mousedown", onDocPointerDown);
  document.removeEventListener("keydown", onKeydown);
  window.removeEventListener("resize", close);
});
</script>

<template>
  <div class="menu-wrap">
    <IconButton ref="trigger" name="settings" :title="t('menu.open')" :on="open" @click="toggle" />
    <Teleport to="body">
      <div
        v-if="open"
        ref="panel"
        class="menu"
        role="menu"
        :style="{ top: `${pos.top}px`, right: `${pos.right}px` }"
      >
        <button type="button" class="item" role="menuitem" @click="go('/match')">
          <span>{{ t("menu.match") }}</span>
          <span v-if="queueCount" class="badge">{{ queueCount }}</span>
        </button>
        <button type="button" class="item" role="menuitem" @click="go('/history')">
          {{ t("menu.history") }}
        </button>

        <div class="divider"></div>

        <div class="row">
          <span class="row-label">{{ t("menu.language") }}</span>
          <select class="select" :value="locale" @change="changeLocale($event.target.value)">
            <option v-for="item in SUPPORTED_LOCALES" :key="item.code" :value="item.code">
              {{ item.label }}
            </option>
          </select>
        </div>
        <div class="row">
          <span class="row-label">{{ t("menu.theme") }}</span>
          <button type="button" class="mini" @click="toggleTheme">
            {{ theme === "dark" ? t("theme.dark") : t("theme.light") }}
          </button>
        </div>

        <div class="divider"></div>

        <button
          type="button"
          class="item"
          role="menuitem"
          :class="{ active: route.path === '/settings' }"
          @click="go('/settings')"
        >
          {{ t("menu.settings") }}
        </button>
        <!-- 版本号跟着入口一起显示：它原先只是底部一行静态文字，
             现在既当入口又保留"一眼看到版本"的作用。 -->
        <button
          type="button"
          class="item"
          role="menuitem"
          :class="{ active: route.path === '/about' }"
          @click="go('/about')"
        >
          <span>{{ t("menu.about") }}</span>
          <span v-if="version" class="ver mono">{{ version }}</span>
        </button>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.menu-wrap {
  display: inline-flex;
}

.menu {
  position: fixed;
  z-index: 90;
  min-width: 208px;
  padding: 5px;
  display: flex;
  flex-direction: column;
  gap: 1px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  box-shadow: 0 10px 30px rgba(16, 20, 28, 0.18);
}

.item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 9px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text);
  font-family: inherit;
  font-size: 12px;
  text-align: left;
  cursor: pointer;
}

.item:hover {
  background: var(--surface-2);
}

.item.active {
  color: var(--accent);
  background: var(--accent-soft);
}

.badge {
  min-width: 16px;
  padding: 0 4px;
  border-radius: 999px;
  background: var(--accent);
  color: #fff;
  font-size: 10px;
  line-height: 16px;
  text-align: center;
}

.divider {
  height: 1px;
  margin: 4px 2px;
  background: var(--border);
}

.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 5px 9px;
}

.row-label {
  font-size: 12px;
  color: var(--text-2);
}

.select {
  appearance: none;
  padding: 4px 22px 4px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  cursor: pointer;
}

.mini {
  padding: 4px 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text-2);
  font-family: inherit;
  font-size: 12px;
  cursor: pointer;
}

.mini:hover {
  border-color: var(--accent);
  color: var(--accent);
}

.ver {
  font-size: 11px;
  color: var(--text-3);
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
}
</style>
