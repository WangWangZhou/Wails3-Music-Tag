<script setup>
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";

import { useAppStore } from "@/stores/app";

const { t } = useI18n();
const router = useRouter();
const appStore = useAppStore();

const info = computed(() => appStore.info);
const version = computed(() => info.value?.version || "—");
const product = computed(() => info.value?.product || "Melotag");

onMounted(async () => {
  // 直接进这一页时 App.vue 的那次加载可能还没回来，兜底拉一次。
  if (!appStore.info) {
    try {
      await appStore.loadInfo();
    } catch {
      // 失败就按占位符显示，没必要在关于页弹错误条。
    }
  }
});
</script>

<template>
  <div class="page">
    <header class="head">
      <div>
        <h1 class="title">{{ t("about.title") }}</h1>
        <p class="sub">{{ t("about.sub") }}</p>
      </div>
      <button class="button" @click="router.push('/library')">{{ t("about.back") }}</button>
    </header>

    <section class="card hero">
      <div class="mark">
        <svg viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round">
          <path d="M19 6v12.5a3.5 3.5 0 1 1-3-3.4V6l8-1.6V15" />
          <circle cx="12" cy="21" r="3.4" />
        </svg>
      </div>
      <div class="hero-text">
        <h2 class="app-name">{{ product }}</h2>
        <p class="version mono">v{{ version }}</p>
        <p class="tagline">{{ t("about.tagline") }}</p>
      </div>
    </section>

    <p class="intro">{{ t("about.intro") }}</p>

    <section class="card">
      <h2 class="card-title">{{ t("about.env") }}</h2>
      <div class="row">
        <span class="label">{{ t("about.platform") }}</span>
        <span class="mono">{{ info?.platform || t("meta.unknown") }}</span>
      </div>
      <div class="row">
        <span class="label">{{ t("about.arch") }}</span>
        <span class="mono">{{ info?.arch || t("meta.unknown") }}</span>
      </div>
    </section>

    <section class="card">
      <h2 class="card-title">{{ t("about.stack") }}</h2>
      <p class="text">{{ t("about.stackValue") }}</p>
    </section>

    <section class="card">
      <h2 class="card-title">{{ t("about.license") }}</h2>
      <p class="text">{{ t("about.licenseValue") }}</p>
      <p class="note">{{ t("about.licenseNote") }}</p>
    </section>

    <p class="end-note">{{ t("about.footer") }}</p>
  </div>
</template>

<style scoped>
.page {
  height: 100%;
  overflow-y: auto;
  padding: 14px 18px 24px;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-width: 880px;
  /* 与设置页一致：内容短、滚动条常驻反而显得挤。 */
  scrollbar-width: none;
  -ms-overflow-style: none;
}

.page::-webkit-scrollbar {
  display: none;
}

/* 与设置页一致：顶栏取消后，每个二级页都要自带返回入口。 */
.head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.sub {
  margin: 3px 0 0;
  font-size: 12px;
  color: var(--text-2);
}

.card {
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--surface);
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.card-title {
  margin: 0 0 2px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.hero {
  flex-direction: row;
  align-items: center;
  gap: 14px;
}

.mark {
  width: 52px;
  height: 52px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 14px;
  background: var(--accent-soft);
  color: var(--accent);
}

.mark svg {
  width: 26px;
  height: 26px;
}

.hero-text {
  min-width: 0;
}

.app-name {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  letter-spacing: 0.01em;
}

.version {
  margin: 2px 0 0;
  font-size: 12px;
  color: var(--text-3);
}

.tagline {
  margin: 6px 0 0;
  font-size: 13px;
  color: var(--text-2);
}

.intro {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--text-2);
}

.row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 26px;
}

.label {
  width: 96px;
  flex: none;
  font-size: 12px;
  color: var(--text-2);
}

.text {
  margin: 0;
  font-size: 12px;
  color: var(--text);
}

.note {
  margin: 0;
  font-size: 11px;
  line-height: 1.6;
  color: var(--text-3);
}

.end-note {
  margin: 4px 0 0;
  padding-bottom: 8px;
  text-align: center;
  font-size: 12px;
  color: var(--text-3);
}

.button {
  flex: none;
  padding: 6px 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  font-family: inherit;
  cursor: pointer;
}

.button:hover {
  border-color: var(--accent);
  color: var(--accent);
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 12px;
}
</style>
