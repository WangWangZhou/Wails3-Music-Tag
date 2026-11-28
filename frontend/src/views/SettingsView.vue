<script setup>
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";

import ProviderConfigDialog from "@/components/ProviderConfigDialog.vue";
import { SUPPORTED_LOCALES } from "@/locales";
import { useMatchStore } from "@/stores/match";
import { useSettingsStore } from "@/stores/settings";

const { t, locale } = useI18n();
const router = useRouter();
const settings = useSettingsStore();
const match = useMatchStore();

const configProvider = ref(null);

const TOOLBAR_MODES = ["icon", "iconText", "text"];

const providers = computed(() => match.providers);
const historyGB = computed(() => Math.round(((settings.value?.history?.limitBytes ?? 0) / 1024 ** 3) * 10) / 10);

onMounted(async () => {
  if (!settings.value) await settings.load();
  await match.loadProviders();
});

async function changeLocale(code) {
  await settings.setLocale(code);
  locale.value = code;
}

async function changeTheme(mode) {
  await settings.setTheme(mode);
}

async function changeToolbarMode(mode) {
  await settings.update({ ui: { toolbarMode: mode } });
}

async function toggleNetwork(event) {
  await settings.setNetworkEnabled(event.target.checked);
}

async function setSearchLimit(event) {
  const n = Number.parseInt(event.target.value, 10);
  if (!Number.isFinite(n) || n < 1 || n > 50) return;
  await settings.setSearchLimit(n);
}

function capOn(p, cap) {
  // 配置没就绪时按钮一律灰色：能力开关本身不能替代 API Key。
  return p.configured !== false && p.enabled && p.activeCapabilities?.[cap] === true;
}

async function toggleCapability(p, cap, on) {
  if (p.needsKey && p.configured === false) {
    configProvider.value = p;
    return;
  }
  await match.toggleCapability(p.id, cap, on);
}

function openProviderConfig(p) {
  configProvider.value = p;
}

async function saveProviderConfig(values) {
  const p = configProvider.value;
  if (!p) return;
  const ok = await match.setProviderKey(p.id, values.apiKey ?? "");
  if (ok) configProvider.value = null;
}

async function toggleProvider(id, event) {
  const enabled = providers.value.filter((p) => p.enabled).map((p) => p.id);
  const next = event.target.checked ? [...new Set([...enabled, id])] : enabled.filter((x) => x !== id);
  // 顺序沿用当前列表，只改启用集合：用户调整过的优先级不该因为开关而丢失。
  await match.saveProviders(next, providers.value.map((p) => p.id));
}

async function move(index, delta) {
  const order = providers.value.map((p) => p.id);
  const target = index + delta;
  if (target < 0 || target >= order.length) return;
  [order[index], order[target]] = [order[target], order[index]];
  const enabled = providers.value.filter((p) => p.enabled).map((p) => p.id);
  await match.saveProviders(enabled, order);
}

async function resetProviders() {
  await match.resetProviders();
}

async function toggleKeepCover(event) {
  await settings.update({ cover: { keepOriginal: event.target.checked } });
}

async function toggleResize(event) {
  await settings.update({ cover: { resize: { enabled: event.target.checked } } });
}

// 界面上按 KB 显示，存的是字节：写标签时按字节判断，换算只在这一层做。
async function setMaxKB(event) {
  const kb = Number.parseInt(event.target.value, 10);
  if (!Number.isFinite(kb) || kb <= 0) return;
  await settings.update({ cover: { resize: { maxBytes: kb * 1024 } } });
}

async function setMaxWidth(event) {
  const px = Number.parseInt(event.target.value, 10);
  if (!Number.isFinite(px) || px <= 0) return;
  await settings.update({ cover: { resize: { maxWidth: px, maxHeight: px } } });
}

async function setHistoryLimit(event) {
  const gb = Number.parseFloat(event.target.value);
  if (!Number.isFinite(gb) || gb <= 0) return;
  await settings.update({ history: { limitBytes: Math.round(gb * 1024 ** 3) } });
}

async function toggleHistory(kind, event) {
  const key = kind === "cover" ? "storeCover" : "storeLyrics";
  await settings.update({ history: { [key]: event.target.checked } });
}

async function setID3(event) {
  await settings.update({ write: { id3Version: event.target.value } });
}

async function toggleKeepMtime(event) {
  await settings.update({ write: { keepMtime: event.target.checked } });
}
</script>

<template>
  <div class="page">
    <header class="head">
      <div>
        <h1 class="title">{{ t("settings.title") }}</h1>
        <p class="sub">{{ t("settings.sub") }}</p>
      </div>
      <button class="button" @click="router.push('/library')">{{ t("settings.back") }}</button>
    </header>

    <p v-if="settings.error" class="banner banner-error" @click="settings.error = ''">
      {{ settings.error }}
    </p>
    <p v-if="match.providersError" class="banner banner-error" @click="match.providersError = ''">
      {{ match.providersError }}
    </p>

    <section class="card">
      <h2 class="card-title">{{ t("settings.appearance") }}</h2>
      <div class="row">
        <span class="label">{{ t("lang.label") }}</span>
        <select class="select" :value="locale" @change="changeLocale($event.target.value)">
          <option v-for="item in SUPPORTED_LOCALES" :key="item.code" :value="item.code">
            {{ item.label }}
          </option>
        </select>
      </div>
      <div class="row">
        <span class="label">{{ t("settings.theme") }}</span>
        <div class="segmented">
          <button
            v-for="mode in ['system', 'light', 'dark']"
            :key="mode"
            class="seg"
            :class="{ on: settings.themeSetting === mode }"
            @click="changeTheme(mode)"
          >
            {{ t(`theme.${mode}`) }}
          </button>
        </div>
      </div>
      <div class="row">
        <span class="label">{{ t("settings.toolbarMode") }}</span>
        <div class="segmented">
          <button
            v-for="mode in TOOLBAR_MODES"
            :key="mode"
            class="seg"
            :class="{ on: settings.ui?.toolbarMode === mode }"
            @click="changeToolbarMode(mode)"
          >
            {{ t(`settings.toolbar.${mode}`) }}
          </button>
        </div>
      </div>
      <p class="note">{{ t("settings.toolbarNote") }}</p>
    </section>

    <section class="card">
      <h2 class="card-title">{{ t("settings.providers") }}</h2>
      <div class="row">
        <span class="label">{{ t("settings.allowNetwork") }}</span>
        <label class="switch">
          <input
            type="checkbox"
            :checked="settings.providers.allowNetwork !== false"
            @change="toggleNetwork"
          />
          <span>{{ settings.providers.allowNetwork !== false ? t("settings.on") : t("settings.off") }}</span>
        </label>
      </div>
      <p class="note">{{ t("settings.networkNote") }}</p>
      <div class="row">
        <span class="label">{{ t("settings.searchLimit") }}</span>
        <div class="inline">
          <input
            class="input mono"
            type="number"
            min="1"
            max="50"
            :value="settings.providers.searchLimit ?? 10"
            @change="setSearchLimit"
          />
          <span class="unit">{{ t("settings.searchLimitUnit") }}</span>
        </div>
      </div>
      <p class="note">{{ t("settings.capabilityNote") }}</p>

      <ul class="providers">
        <li v-for="(p, index) in providers" :key="p.id" class="provider" :class="{ off: !p.enabled }">
          <label class="provider-check">
            <input type="checkbox" :checked="p.enabled" @change="toggleProvider(p.id, $event)" />
            <span class="provider-name">{{ p.name }}</span>
          </label>

          <span class="caps">
            <button
              v-for="cap in p.capabilities"
              :key="cap"
              type="button"
              class="cap"
              :class="{ on: capOn(p, cap) }"
              :title="t('settings.capabilityHint')"
              @click="toggleCapability(p, cap, !capOn(p, cap))"
            >
              {{ t(`match.cap.${cap}`) }}
            </button>
          </span>

          <button
            v-if="p.needsKey"
            class="key-state"
            :class="{ ok: p.configured }"
            :title="t('settings.providerSettings')"
            @click="openProviderConfig(p)"
          >
            {{ t("settings.keyMissing") }}
          </button>

          <span class="order">
            <button class="mini" :disabled="index === 0" @click="move(index, -1)">↑</button>
            <button class="mini" :disabled="index === providers.length - 1" @click="move(index, 1)">↓</button>
          </span>

          <p v-if="p.note" class="provider-note">{{ p.note }}</p>
        </li>
      </ul>

      <div class="row">
        <span class="label"></span>
        <button class="button" @click="resetProviders">{{ t("settings.resetProviders") }}</button>
      </div>
    </section>

    <section class="card">
      <h2 class="card-title">{{ t("settings.cover") }}</h2>
      <div class="row">
        <span class="label">{{ t("settings.keepCover") }}</span>
        <label class="switch">
          <input type="checkbox" :checked="settings.cover.keepOriginal" @change="toggleKeepCover" />
          <span>{{ settings.cover.keepOriginal ? t("settings.on") : t("settings.off") }}</span>
        </label>
      </div>
      <p class="note">{{ t("settings.keepCoverNote") }}</p>
      <div class="row">
        <span class="label">{{ t("settings.resize") }}</span>
        <label class="switch">
          <input type="checkbox" :checked="settings.cover.resize?.enabled" @change="toggleResize" />
          <span>{{ settings.cover.resize?.enabled ? t("settings.on") : t("settings.off") }}</span>
        </label>
      </div>
      <div v-if="settings.cover.resize?.enabled" class="row">
        <span class="label">{{ t("settings.maxSize") }}</span>
        <div class="inline">
          <input
            class="input mono"
            type="number"
            :value="Math.round((settings.cover.resize?.maxBytes ?? 0) / 1024)"
            @change="setMaxKB"
          />
          <span class="unit">KB</span>
          <input
            class="input mono"
            type="number"
            :value="settings.cover.resize?.maxWidth"
            @change="setMaxWidth"
          />
          <span class="unit">px</span>
        </div>
      </div>
    </section>

    <section class="card">
      <h2 class="card-title">{{ t("settings.history") }}</h2>
      <div class="row">
        <span class="label">{{ t("settings.historyLimit") }}</span>
        <div class="inline">
          <input class="input mono" type="number" min="1" :value="historyGB" @change="setHistoryLimit" />
          <span class="unit">GB</span>
        </div>
      </div>
      <div class="row">
        <span class="label">{{ t("settings.storeCover") }}</span>
        <label class="switch">
          <input type="checkbox" :checked="settings.value?.history?.storeCover" @change="toggleHistory('cover', $event)" />
          <span>{{ settings.value?.history?.storeCover ? t("settings.on") : t("settings.off") }}</span>
        </label>
      </div>
      <div class="row">
        <span class="label">{{ t("settings.storeLyrics") }}</span>
        <label class="switch">
          <input type="checkbox" :checked="settings.value?.history?.storeLyrics" @change="toggleHistory('lyrics', $event)" />
          <span>{{ settings.value?.history?.storeLyrics ? t("settings.on") : t("settings.off") }}</span>
        </label>
      </div>
      <p class="note">{{ t("settings.historyNote") }}</p>
    </section>

    <section class="card">
      <h2 class="card-title">{{ t("settings.write") }}</h2>
      <div class="row">
        <span class="label">{{ t("settings.id3") }}</span>
        <select class="select" :value="settings.write.id3Version || ''" @change="setID3">
          <option value="">{{ t("settings.id3Auto") }}</option>
          <option value="2.3">ID3v2.3</option>
          <option value="2.4">ID3v2.4</option>
        </select>
      </div>
      <div class="row">
        <span class="label">{{ t("settings.keepMtime") }}</span>
        <label class="switch">
          <input type="checkbox" :checked="settings.write.keepMtime !== false" @change="toggleKeepMtime" />
          <span>{{ settings.write.keepMtime !== false ? t("settings.on") : t("settings.off") }}</span>
        </label>
      </div>
    </section>

    <p class="end-note">{{ t("settings.end") }}</p>

    <ProviderConfigDialog
      :open="Boolean(configProvider)"
      :provider="configProvider"
      @close="configProvider = null"
      @save="saveProviderConfig"
    />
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
  scrollbar-width: none; /* Firefox */
  -ms-overflow-style: none; /* IE/旧 Edge */
}

.page::-webkit-scrollbar {
  display: none; /* Chrome / Edge / Safari */
}

.end-note {
  margin: 4px 0 0;
  padding-bottom: 8px;
  text-align: center;
  font-size: 12px;
  color: var(--text-2);
}

/* 顶栏取消后，设置页需要自己的返回入口，否则只能靠菜单再点一次曲库。 */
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

.row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 26px;
}

.label {
  width: 128px;
  flex: none;
  font-size: 12px;
  color: var(--text-2);
}

.note {
  margin: 0;
  font-size: 11px;
  color: var(--text-3);
  line-height: 1.6;
}

.inline {
  display: flex;
  align-items: center;
  gap: 6px;
}

.input {
  width: 240px;
  padding: 5px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
}

.input.mono {
  width: 88px;
  font-family: "Cascadia Mono", "Consolas", monospace;
}

.unit {
  font-size: 11px;
  color: var(--text-3);
}

.select {
  padding: 5px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
}

.segmented {
  display: inline-flex;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  overflow: hidden;
}

.seg {
  border: none;
  background: var(--surface);
  color: var(--text-2);
  font-size: 12px;
  padding: 5px 12px;
  cursor: pointer;
}

.seg + .seg {
  border-left: 1px solid var(--border);
}

.seg.on {
  background: var(--accent-soft);
  color: var(--accent);
}

.providers {
  list-style: none;
  margin: 2px 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.provider {
  display: grid;
  grid-template-columns: 150px minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  font-size: 12px;
}

.provider:hover {
  background: var(--surface-2);
}

.provider.off {
  opacity: 0.55;
}

.provider-check {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
}

.provider-name {
  font-weight: 500;
}

.caps {
  display: inline-flex;
  gap: 4px;
}

.cap {
  font-size: 10px;
  padding: 2px 7px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-3);
  cursor: pointer;
  line-height: 1.4;
}

.cap:hover {
  border-color: var(--border-strong);
}

.cap.on {
  background: rgba(31, 145, 90, 0.12);
  border-color: var(--ok);
  color: var(--ok);
}

/* 源未勾选时能力标签一律灰显，避免只灰一部分造成视觉不一致。 */
.provider.off .cap,
.provider.off .cap.on {
  background: var(--surface-2);
  border-color: var(--border);
  color: var(--text-3);
}

/* 与开关旁边的“关闭/开”同为纯文字，避免看起来像能力按钮。 */
.key-state {
  padding: 0;
  border: none;
  background: none;
  color: var(--text-2);
  font-size: 12px;
  cursor: pointer;
}

.key-state:hover {
  color: var(--accent);
  text-decoration: underline;
}

.key-state.ok {
  color: var(--ok);
}

.order {
  display: inline-flex;
  gap: 2px;
}

.mini {
  width: 20px;
  height: 20px;
  line-height: 1;
  border-radius: 4px;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text-2);
  font-size: 11px;
  cursor: pointer;
}

.mini:disabled {
  opacity: 0.4;
  cursor: default;
}

.provider-note {
  grid-column: 1 / -1;
  margin: 0 0 2px 18px;
  font-size: 10px;
  color: var(--text-3);
  line-height: 1.5;
}

.switch {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-2);
  cursor: pointer;
}

.button {
  padding: 5px 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
}

.button:hover:not(:disabled) {
  border-color: var(--accent);
  color: var(--accent);
}

.banner {
  margin: 0;
  padding: 6px 10px;
  border-radius: var(--radius-sm);
  font-size: 12px;
  cursor: pointer;
}

.banner-error {
  background: var(--danger-soft, rgba(220, 60, 60, 0.12));
  color: var(--danger, #c0392b);
}
</style>
