<script setup>
import { computed, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";

import { MatchService, MediaService } from "@backend/service";
import ContextMenu from "@/components/ContextMenu.vue";
import { useLibraryStore } from "@/stores/library";
import { useMatchStore } from "@/stores/match";
import { COVER_TYPES, FRONT_COVER } from "@/utils/coverTypes";
import { describeError } from "@/utils/error";

defineProps({
  disabled: { type: Boolean, default: false },
  // 嵌进标签页时只要方框：尺寸/类型/提示语在「封面」独立页已经有一份，
  // 窄栏里再重复一遍会把表单挤下去。
  compact: { type: Boolean, default: false },
});

const { t } = useI18n();
const store = useLibraryStore();
const match = useMatchStore();

const cover = computed(() => store.cover);
const loading = computed(() => store.coverLoading);
const trackId = computed(() => store.detail?.track?.id || store.activeId || "");
const pictures = computed(() => store.detail?.pictures ?? []);
const currentType = computed(() => cover.value?.type ?? FRONT_COVER);

// MP4 的 covr 只有一个槽位，没有类型位。菜单不禁用会让用户以为改成功了。
const isMP4 = computed(() => (store.detail?.track?.format || "").toLowerCase().startsWith("m4a"));

const src = computed(() =>
  cover.value?.base64 ? `data:${cover.value.mime};base64,${cover.value.base64}` : ""
);

const sizeText = computed(() => {
  const bytes = cover.value?.size ?? 0;
  if (!bytes) return "—";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`;
});

const typeLabel = computed(() => {
  const item = COVER_TYPES.find((x) => x.value === currentType.value);
  return item ? t(item.key) : t("coverType.other");
});

// 导出文件名默认"艺术家 - 专辑"；缺信息时回落到文件名主干。
const exportName = computed(() => {
  const track = store.detail?.track;
  const tags = store.detail?.tags ?? {};
  const base =
    tags.artist && tags.album
      ? `${tags.artist} - ${tags.album}`
      : (track?.fileName ?? "cover").replace(/\.[^.]+$/, "");
  const safe = base.replace(/[\\/:*?"<>|]/g, "_");
  const ext = cover.value?.mime === "image/png" ? "png" : "jpg";
  return `${safe}.${ext}`;
});

const menu = reactive({ open: false, x: 0, y: 0 });
const typeOpen = ref(false);
const pictureOpen = ref(false);
const picker = reactive({ open: false, loading: false, items: [], error: "" });

const menuItems = computed(() => [
  { key: "local", label: t("media.menuLocal") },
  { key: "network", label: t("media.menuNetwork") },
  { key: "fromTag", label: t("media.menuFromTag"), disabled: pictures.value.length <= 1 },
  { divider: true },
  { key: "type", label: t("media.menuType"), disabled: !cover.value },
  { divider: true },
  { key: "open", label: t("media.menuOpen"), disabled: !cover.value },
  { key: "export", label: t("media.export"), disabled: !cover.value },
  { key: "remove", label: t("media.remove"), danger: true, disabled: !cover.value },
]);

function pick() {
  if (!store.activeId) return;
  store.pickAndSetCover();
}

function openMenu(event) {
  menu.x = event.clientX;
  menu.y = event.clientY;
  menu.open = true;
}

async function onMenu(key) {
  switch (key) {
    case "local":
      pick();
      break;
    case "network":
      await openPicker();
      break;
    case "fromTag":
      pictureOpen.value = true;
      break;
    case "type":
      typeOpen.value = true;
      break;
    case "open":
      await store.openCover();
      break;
    case "export":
      await store.exportCover(undefined, exportName.value);
      break;
    case "remove":
      await store.removeCover();
      break;
  }
}

// openPicker 只搜图片：落进网格的每一项都是一张可用的图，
// 不会混进"有封面但没有图"的空候选。
async function openPicker() {
  if (!trackId.value) return;
  picker.open = true;
  picker.loading = true;
  picker.items = [];
  picker.error = "";
  try {
    if (match.providers.length === 0) await match.loadProviders();
    picker.items = (await MatchService.SearchCover(trackId.value, match.enabledProviderIds("cover"))) ?? [];
  } catch (err) {
    picker.error = describeError(err);
  } finally {
    picker.loading = false;
  }
}

// pickRemote 直接把图交给后端暂存：这条路径不需要候选缓存，
// 网络封面用完即弃，不必为它维护一份 match 会话。
async function pickRemote(item) {
  if (!trackId.value) return;
  try {
    const res = await MediaService.SetCoverFromBase64(trackId.value, item.base64);
    if (res?.track) store.mergeRow(res.track);
    await store.loadCover(trackId.value);
    store.notice = { key: "media.coverStaged", params: {} };
    picker.open = false;
  } catch (err) {
    picker.error = describeError(err);
  }
}

async function chooseType(value) {
  await store.setCoverType(value);
  typeOpen.value = false;
}

async function pickFromTag(index) {
  await store.setCoverFromPicture(index);
  pictureOpen.value = false;
}

// 从文件标签选图的列表要显示每张图的类型名。
function coverTypeName(value) {
  const item = COVER_TYPES.find((x) => x.value === value);
  return item ? t(item.key) : "—";
}
</script>

<template>
  <div class="cover-panel" :class="{ compact }">
    <button
      type="button"
      class="frame"
      :class="{ empty: !src }"
      :disabled="disabled"
      :title="t('media.replace')"
      @click="pick"
      @contextmenu.prevent="openMenu"
    >
      <img v-if="src" :src="src" :alt="t('media.cover')" />
      <span v-else class="placeholder">
        <svg viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round">
          <rect x="4" y="6" width="24" height="20" rx="3" />
          <circle cx="11" cy="13" r="2" />
          <path d="M5 23l7-7 5 5 4-3 6 6" />
        </svg>
        <span>{{ t("media.coverNone") }}</span>
      </span>
      <span v-if="loading" class="badge">{{ t("footer.busy") }}…</span>
      <span v-else-if="cover?.staged" class="badge staged">{{ t("media.staged") }}</span>
    </button>

    <!-- 独立页要给按钮，不能只靠右键：这里没有别的地方能看到"能做什么"。
         标签页里的紧凑形态不显示，372px 宽的编辑栏塞不下五个按钮。 -->
    <div v-if="!compact" class="actions">
      <button type="button" class="button" :disabled="disabled" @click="pick">
        {{ t("media.actionsLocal") }}
      </button>
      <button type="button" class="button" :disabled="disabled" @click="openPicker">
        {{ t("media.actionsNetwork") }}
      </button>
      <button type="button" class="button" :disabled="!cover" @click="store.openCover()">
        {{ t("media.menuOpen") }}
      </button>
      <button
        type="button"
        class="button"
        :disabled="!cover"
        @click="store.exportCover(undefined, exportName)"
      >
        {{ t("media.export") }}
      </button>
      <button type="button" class="button danger" :disabled="!cover" @click="store.removeCover()">
        {{ t("media.remove") }}
      </button>
    </div>

    <div v-if="!compact" class="meta">
      <span v-if="cover">{{ cover.width }}×{{ cover.height }}</span>
      <span v-if="cover">{{ cover.mime }}</span>
      <span v-if="cover" class="type">{{ typeLabel }}</span>
      <span class="mono">{{ sizeText }}</span>
    </div>

    <p v-if="!compact" class="hint">
      {{ cover?.staged ? t("media.stagedHint") : t("media.coverHint") }}
    </p>

    <ContextMenu
      :open="menu.open"
      :x="menu.x"
      :y="menu.y"
      :items="menuItems"
      @select="onMenu"
      @close="menu.open = false"
    />

    <!-- 网络搜图：只出图，点图即暂存 -->
    <div v-if="picker.open" class="overlay" @click.self="picker.open = false">
      <section class="dialog">
        <header class="dialog-head">
          <h3>{{ t("media.searchTitle") }}</h3>
          <button class="close" @click="picker.open = false">×</button>
        </header>
        <p v-if="picker.loading" class="dialog-hint">{{ t("match.searching") }}</p>
        <p v-else-if="!picker.items.length" class="dialog-hint">
          {{ picker.error || t("media.searchEmpty") }}
        </p>
        <div v-else class="grid">
          <button
            v-for="item in picker.items"
            :key="item.candidateId"
            type="button"
            class="cell"
            :title="item.providerName"
            @click="pickRemote(item)"
          >
            <img :src="`data:${item.mime || 'image/jpeg'};base64,${item.base64}`" alt="" />
          </button>
        </div>
      </section>
    </div>

    <!-- 封面类型 -->
    <div v-if="typeOpen" class="overlay" @click.self="typeOpen = false">
      <section class="dialog narrow">
        <header class="dialog-head">
          <h3>{{ t("media.typeTitle") }}</h3>
          <button class="close" @click="typeOpen = false">×</button>
        </header>
        <p v-if="isMP4" class="dialog-hint">{{ t("media.typeHint") }}</p>
        <div class="type-list">
          <button
            v-for="item in COVER_TYPES"
            :key="item.value"
            type="button"
            class="type-row"
            :class="{ on: currentType === item.value }"
            :disabled="isMP4"
            @click="chooseType(item.value)"
          >
            <span>{{ t(item.key) }}</span>
            <span v-if="currentType === item.value" class="tick">✓</span>
          </button>
        </div>
      </section>
    </div>

    <!-- 从文件标签中选择 -->
    <div v-if="pictureOpen" class="overlay" @click.self="pictureOpen = false">
      <section class="dialog narrow">
        <header class="dialog-head">
          <h3>{{ t("media.pictureTitle") }}</h3>
          <button class="close" @click="pictureOpen = false">×</button>
        </header>
        <p class="dialog-hint">{{ t("media.pictureHint") }}</p>
        <div class="type-list">
          <button
            v-for="(pic, index) in pictures"
            :key="index"
            type="button"
            class="type-row"
            :class="{ on: pic.type === currentType }"
            @click="pickFromTag(index)"
          >
            <span>{{ t("media.pictureMeta", { n: index + 1, w: pic.width, h: pic.height }) }}</span>
            <span class="pic-type">{{ coverTypeName(pic.type) }}</span>
          </button>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.cover-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

/* 标签页里的紧凑形态：只出一个方框，宽度约编辑栏的四成。
   不设 max-width 时 1:1 会把整列撑成正方形，把下面的字段全推走。 */
.cover-panel.compact {
  align-items: flex-start;
}

.cover-panel.compact .frame {
  width: 140px;
  max-width: 100%;
}

.cover-panel.compact .placeholder {
  gap: 6px;
}

.cover-panel.compact .placeholder svg {
  width: 28px;
  height: 28px;
}

.frame {
  position: relative;
  display: grid;
  place-items: center;
  width: 100%;
  aspect-ratio: 1;
  padding: 0;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--bg-2, rgba(0, 0, 0, 0.03));
  overflow: hidden;
  cursor: pointer;
}

.frame:hover {
  border-color: var(--accent);
}

.frame img {
  width: 100%;
  height: 100%;
  object-fit: contain;
  display: block;
}

.placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  color: var(--text-3);
  font-size: 12px;
}

.placeholder svg {
  width: 40px;
  height: 40px;
  opacity: 0.6;
}

.badge {
  position: absolute;
  right: 8px;
  bottom: 8px;
  padding: 1px 6px;
  border-radius: 999px;
  background: rgba(16, 20, 28, 0.62);
  color: #fff;
  font-size: 11px;
}

.badge.staged {
  top: 8px;
  bottom: auto;
  left: 8px;
  right: auto;
  background: var(--accent);
}

/* 独立页的按钮行：与右键菜单同一批动作，但让"能做什么"一眼可见。 */
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.button {
  padding: 6px 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  font-family: inherit;
  cursor: pointer;
}

.button:hover:not(:disabled) {
  border-color: var(--accent);
  color: var(--accent);
}

.button.danger:hover:not(:disabled) {
  border-color: var(--danger, #c0392b);
  color: var(--danger, #c0392b);
}

.button:disabled {
  opacity: 0.5;
  cursor: default;
}

.meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--text-3);
}

.meta .type {
  padding: 1px 6px;
  border-radius: 8px;
  background: var(--accent-soft);
  color: var(--accent);
}

.hint {
  margin: 0;
  font-size: 11px;
  line-height: 1.6;
  color: var(--text-3);
}

/* ---------- 弹层 ---------- */
.overlay {
  position: fixed;
  inset: 0;
  z-index: 70;
  display: grid;
  place-items: center;
  background: rgba(16, 20, 28, 0.42);
  padding: 24px;
}

.dialog {
  width: min(760px, 100%);
  max-height: 86vh;
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  box-shadow: 0 24px 60px rgba(16, 20, 28, 0.28);
  overflow: hidden;
}

.dialog.narrow {
  width: 380px;
}

.dialog-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-bottom: 1px solid var(--border);
}

.dialog-head h3 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.close {
  border: 0;
  background: transparent;
  color: var(--text-3);
  font-size: 18px;
  cursor: pointer;
}

.dialog-hint {
  margin: 0;
  padding: 14px;
  font-size: 12px;
  color: var(--text-3);
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
  gap: 10px;
  padding: 14px;
  overflow: auto;
}

.cell {
  padding: 0;
  aspect-ratio: 1;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  overflow: hidden;
  background: var(--bg-2, rgba(0, 0, 0, 0.03));
  cursor: pointer;
}

.cell img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.cell:hover {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}

.type-list {
  overflow: auto;
  padding: 6px;
}

.type-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  width: 100%;
  padding: 7px 10px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text);
  font-size: 12px;
  text-align: left;
  cursor: pointer;
}

.type-row:hover:not(:disabled) {
  background: var(--surface-2);
}

.type-row.on {
  background: var(--accent-soft);
  color: var(--accent);
}

.type-row:disabled {
  color: var(--text-3);
  cursor: default;
}

.tick,
.pic-type {
  color: var(--accent);
  font-size: 11px;
}
</style>
