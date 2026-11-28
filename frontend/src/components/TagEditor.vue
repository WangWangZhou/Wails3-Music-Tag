<script setup>
import { computed, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import CoverPanel from "@/components/CoverPanel.vue";
import IconButton from "@/components/IconButton.vue";
import LyricsPanel from "@/components/LyricsPanel.vue";
import { useLibraryStore } from "@/stores/library";

const props = defineProps({
  detail: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
});

const emit = defineEmits(["patch", "save", "discard", "quick-media"]);
const { t } = useI18n();
const store = useLibraryStore();

const tab = ref("tag");

const form = reactive({
  title: "",
  artist: "",
  album: "",
  albumArtist: "",
  composer: "",
  genre: "",
  comment: "",
  year: 0,
  trackNumber: 0,
  trackTotal: 0,
  discNumber: 0,
  discTotal: 0,
});

// 只在切换文件或磁盘内容变化时回填表单。
// 每次 patch 之后 detail 会被整体替换，如果无条件覆盖表单，
// 用户正在输入的那一格会被改写，光标随之跳走。
watch(
  () => props.detail,
  (detail) => {
    if (!detail?.tags) return;
    Object.assign(form, detail.tags);
  },
  { immediate: true, deep: false }
);

// 换歌时清掉上一首的封面与歌词，否则会短暂显示错的内容。
watch(
  () => props.detail?.track?.id,
  (id) => {
    store.cover = null;
    store.lyrics = null;
    if (!id) return;
    ensureMedia(id);
  }
);

// 切页或换歌后补齐缺的媒体。标签页现在同时显示歌词预览与封面方框，
// 两者都缺就不能只挑一个读；已加载过的直接复用，不重复读盘。
watch(tab, () => {
  const id = props.detail?.track?.id;
  if (!id) return;
  ensureMedia(id);
});

function ensureMedia(id) {
  if (!store.cover) store.loadCover(id);
  if (!store.lyrics) store.loadLyrics(id);
}

const track = computed(() => props.detail?.track ?? null);
const caps = computed(() => props.detail?.capabilities ?? { writable: false });
const pictures = computed(() => props.detail?.pictures ?? []);
const warnings = computed(() => props.detail?.warnings ?? []);
const dirty = computed(() => Boolean(track.value?.dirty));

const tabs = computed(() => [
  { key: "tag", label: t("lib.tabTags") },
  { key: "cover", label: t("lib.cover") },
  { key: "lyrics", label: t("lyrics.title") },
]);

function onText(field, event) {
  emit("patch", field, event.target.value);
}

function onNumber(field, event) {
  const n = Number.parseInt(event.target.value, 10);
  emit("patch", field, Number.isFinite(n) && n > 0 ? n : 0);
}

// 标签页里的歌词框只做「预览 + 导入入口」：清洗、偏移、导出这些高级操作
// 留给歌词独立页。这里一律只暂存，仍需点保存才落盘。
const lyricMenu = ref(false);

// 单行框放不下整篇歌词，取第一句有内容的行。LRC 的 [ti:]/[ar:] 元信息行
// 和行首时间戳都要剥掉，否则预览里永远只看到「[ti:青花瓷]」。
function lyricLines(text) {
  if (!text) return [];
  return text
    .split(/\r?\n/)
    .map((raw) => raw.replace(/\[[^\]]*\]/g, "").trim())
    .filter(Boolean);
}

const lyricLine = computed(() => lyricLines(store.lyrics?.text)[0] ?? "");
const lyricTip = computed(() => lyricLines(store.lyrics?.text).slice(0, 8).join("\n"));

async function importSibling() {
  lyricMenu.value = false;
  const res = await store.importSiblingLyrics();
  if (!res?.text) return;
  // 命中的文件名要告诉用户：同名 .lrc 可能有好几个，得让人知道读的是哪个。
  const name = res.path ? res.path.split(/[\\/]/).pop() : "";
  await store.saveLyrics(
    res.text,
    undefined,
    name ? { key: "media.lyricsSibling", params: { name } } : null
  );
}

async function importLocal() {
  lyricMenu.value = false;
  const res = await store.importLyrics();
  if (res?.text) await store.saveLyrics(res.text);
}

function importNetwork() {
  lyricMenu.value = false;
  emit("quick-media", "lyrics");
}

function formatSize(bytes) {
  if (!bytes) return "—";
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`;
}
</script>

<template>
  <aside class="editor">
    <header class="head">
      <div class="head-text">
        <h2 class="title">{{ t("lib.editor") }}</h2>
        <p v-if="track" class="subtitle" :title="track.path">{{ track.fileName }}</p>
        <p v-else class="subtitle muted">{{ t("lib.editorEmpty") }}</p>
      </div>
      <div v-if="track" class="head-actions">
        <IconButton
          name="discard"
          :title="t('lib.discard')"
          :disabled="!dirty || saving"
          @click="emit('discard')"
        />
        <IconButton
          name="save"
          primary
          :title="caps.writable ? (saving ? t('lib.saving') : t('lib.save')) : t('lib.readonly')"
          :disabled="!dirty || saving || !caps.writable"
          @click="emit('save')"
        />
      </div>
    </header>

    <div v-if="!track && !loading" class="placeholder">
      <div class="placeholder-mark">
        <svg viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round">
          <path d="M19 6v12.5a3.5 3.5 0 1 1-3-3.4V6l8-1.6V15" />
          <circle cx="12" cy="21" r="3.4" />
        </svg>
      </div>
      <p>{{ t("lib.editorEmpty") }}</p>
    </div>

    <div v-else-if="loading" class="placeholder">
      <p class="muted">{{ t("footer.busy") }}…</p>
    </div>

    <div v-else class="body">
      <nav class="tabs">
        <button
          v-for="item in tabs"
          :key="item.key"
          class="tab"
          :class="{ on: tab === item.key }"
          @click="tab = item.key"
        >
          {{ item.label }}
        </button>
      </nav>

      <div v-if="tab === 'tag'" class="form">
      <div v-if="!caps.writable" class="readonly-note">
        <strong>{{ t("lib.readonly") }}</strong>
        <span>{{ caps.reason }}</span>
      </div>

      <label class="field">
        <span class="label">{{ t("lib.colTitle") }}</span>
        <input class="input" :value="form.title" @change="onText('title', $event)" />
      </label>

      <div class="row">
        <label class="field">
          <span class="label">{{ t("lib.colArtist") }}</span>
          <input class="input" :value="form.artist" @change="onText('artist', $event)" />
        </label>
        <label class="field">
          <span class="label">{{ t("lib.albumArtist") }}</span>
          <input class="input" :value="form.albumArtist" @change="onText('albumArtist', $event)" />
        </label>
      </div>

      <label class="field">
        <span class="label">{{ t("lib.album") }}</span>
        <input class="input" :value="form.album" @change="onText('album', $event)" />
      </label>

      <div class="row">
        <label class="field">
          <span class="label">{{ t("lib.composer") }}</span>
          <input class="input" :value="form.composer" @change="onText('composer', $event)" />
        </label>
        <label class="field">
          <span class="label">{{ t("lib.genre") }}</span>
          <input class="input" :value="form.genre" @change="onText('genre', $event)" />
        </label>
      </div>

      <div class="row row-num">
        <label class="field">
          <span class="label">{{ t("lib.year") }}</span>
          <input
            class="input mono"
            type="number"
            min="0"
            :value="form.year || ''"
            @change="onNumber('year', $event)"
          />
        </label>
        <label class="field">
          <span class="label">{{ t("lib.track") }}</span>
          <div class="pair">
            <input
              class="input mono"
              type="number"
              min="0"
              :value="form.trackNumber || ''"
              @change="onNumber('trackNumber', $event)"
            />
            <span class="slash">/</span>
            <input
              class="input mono"
              type="number"
              min="0"
              :value="form.trackTotal || ''"
              @change="onNumber('trackTotal', $event)"
            />
          </div>
        </label>
        <label class="field">
          <span class="label">{{ t("lib.disc") }}</span>
          <div class="pair">
            <input
              class="input mono"
              type="number"
              min="0"
              :value="form.discNumber || ''"
              @change="onNumber('discNumber', $event)"
            />
            <span class="slash">/</span>
            <input
              class="input mono"
              type="number"
              min="0"
              :value="form.discTotal || ''"
              @change="onNumber('discTotal', $event)"
            />
          </div>
        </label>
      </div>

      <label class="field">
        <span class="label">{{ t("lib.comment") }}</span>
        <textarea class="input textarea" rows="1" :value="form.comment" @change="onText('comment', $event)"></textarea>
      </label>

      <!-- 歌词：只读预览 + 导入入口。真正的编辑能力在「歌词」独立页。 -->
      <div class="field">
        <span class="label">{{ t("lib.lyricPreview") }}</span>
        <div class="lyric-row">
          <input
            class="input lyric-input"
            readonly
            :value="lyricLine"
            :placeholder="t('lib.lyricEmpty')"
            :title="lyricTip"
          />
          <div class="split">
            <button
              type="button"
              class="split-main"
              :disabled="!caps.writable"
              :title="t('lib.lyricAutoHint')"
              @click="importSibling"
            >
              {{ t("lib.lyricImport") }}
            </button>
            <button
              type="button"
              class="split-toggle"
              :disabled="!caps.writable"
              :title="t('lib.lyricImport')"
              @click="lyricMenu = !lyricMenu"
            >
              <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round">
                <path d="M3 4.5 6 7.5l3-3" />
              </svg>
            </button>
          </div>
          <div v-if="lyricMenu" class="menu-mask" @click="lyricMenu = false"></div>
          <div v-if="lyricMenu" class="menu">
            <button type="button" class="menu-item" @click="importLocal">
              {{ t("lib.lyricImportLocal") }}
            </button>
            <button type="button" class="menu-item" @click="importNetwork">
              {{ t("lib.lyricImportNetwork") }}
            </button>
          </div>
        </div>
      </div>

      <!-- 封面：与歌词预览同样只放一个入口，右键出完整菜单。
           能力要单看 coverWritable——MP4 能改标签却写不了封面。 -->
      <div class="field">
        <span class="label">{{ t("lib.cover") }}</span>
        <CoverPanel compact :disabled="!caps.writable || !caps.coverWritable" />
      </div>

      <section class="info">
        <div class="info-row">
          <span class="info-label">{{ t("lib.format") }}</span>
          <span class="mono">{{ track.format }}<template v-if="caps.id3Version"> · ID3v{{ caps.id3Version }}</template></span>
        </div>
        <div class="info-row">
          <span class="info-label">{{ t("lib.size") }}</span>
          <span class="mono">{{ formatSize(track.size) }}</span>
        </div>
        <div class="info-row">
          <span class="info-label">{{ t("lib.colDuration") }}</span>
          <span class="mono">
            {{ track.props?.probed ? `${track.props.duration.toFixed(1)}s` : t("lib.statusUnread") }}
          </span>
        </div>
        <div class="info-row">
          <span class="info-label">{{ t("lib.cover") }}</span>
          <span v-if="pictures.length" class="mono">
            {{ pictures[0].width }}×{{ pictures[0].height }} · {{ pictures[0].mime }}
          </span>
          <span v-else class="muted">{{ t("lib.coverNone") }}</span>
        </div>
        <div class="info-row info-path">
          <span class="info-label">{{ t("lib.path") }}</span>
          <span class="mono path" :title="track.path">{{ track.path }}</span>
        </div>
      </section>

      <div v-if="warnings.length" class="warnings">
        <p class="warn-title">{{ t("lib.warnings") }}</p>
        <p v-for="(w, i) in warnings" :key="i" class="warn-item">{{ w }}</p>
      </div>
      </div>

      <div v-else class="panel">
        <!-- 封面与标签是两条独立的写入路径，能力也要分别判断：
             MP4 里能改标签却写不了封面的情况是真实存在的。 -->
        <CoverPanel v-if="tab === 'cover'" :disabled="!caps.writable || !caps.coverWritable" />
        <LyricsPanel v-else :disabled="!caps.writable" />
      </div>
    </div>
  </aside>
</template>

<style scoped>
.editor {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100%;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  overflow: hidden;
}

.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  border-bottom: 1px solid var(--border);
  flex: none;
}

.head-text {
  flex: 1;
  min-width: 0;
}

.title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
}

.subtitle {
  margin: 2px 0 0;
  font-size: 12px;
  color: var(--text-2);
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.head-actions {
  display: flex;
  gap: 6px;
  flex: none;
}

.placeholder {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--text-3);
  font-size: 13px;
}

.placeholder-mark {
  width: 44px;
  height: 44px;
  border-radius: 14px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  color: var(--accent);
}

.placeholder-mark svg {
  width: 24px;
  height: 24px;
}

.form {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.tabs {
  display: flex;
  gap: 2px;
  padding: 8px 12px 0;
  border-bottom: 1px solid var(--border);
  flex: none;
}

.tab {
  padding: 6px 10px;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--text-3);
  font-size: 12px;
  cursor: pointer;
}

.tab:hover {
  color: var(--text);
}

.tab.on {
  color: var(--accent);
  border-bottom-color: var(--accent);
}

.panel {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px;
  display: flex;
  flex-direction: column;
}

/* ---------- 歌词预览 + 导入分组按钮 ---------- */
.lyric-row {
  position: relative;
  display: flex;
  align-items: stretch;
  gap: 6px;
}

.lyric-input {
  flex: 1;
  min-width: 0;
  cursor: default;
  color: var(--text-2);
  text-overflow: ellipsis;
}

/* 只读框不接受输入，focus 高亮会让人误以为可以编辑。 */
.lyric-input:focus {
  border-color: var(--border);
  box-shadow: none;
}

.split {
  display: flex;
  flex: none;
}

.split-main {
  padding: 0 10px;
  border: 1px solid var(--border-strong);
  border-right: 0;
  border-radius: var(--radius-sm) 0 0 var(--radius-sm);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  font-family: inherit;
  cursor: pointer;
}

.split-toggle {
  display: grid;
  place-items: center;
  width: 24px;
  border: 1px solid var(--border-strong);
  border-radius: 0 var(--radius-sm) var(--radius-sm) 0;
  background: var(--surface);
  color: var(--text-3);
  cursor: pointer;
}

.split-toggle svg {
  width: 10px;
  height: 10px;
}

.split-main:hover:not(:disabled),
.split-toggle:hover:not(:disabled) {
  border-color: var(--accent);
  color: var(--accent);
}

.split-main:disabled,
.split-toggle:disabled {
  opacity: 0.5;
  cursor: default;
}

/* 菜单罩层铺满窗口：点外面即关闭，不用逐个元素挂 handler。 */
.menu-mask {
  position: fixed;
  inset: 0;
  z-index: 40;
}

.menu {
  position: absolute;
  right: 0;
  top: calc(100% + 4px);
  z-index: 41;
  min-width: 132px;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  box-shadow: 0 10px 24px rgba(16, 20, 28, 0.16);
}

.menu-item {
  display: block;
  width: 100%;
  padding: 6px 10px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text);
  font-size: 12px;
  font-family: inherit;
  text-align: left;
  cursor: pointer;
}

.menu-item:hover {
  background: var(--surface-2);
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.label {
  font-size: 11px;
  color: var(--text-3);
}

.input {
  width: 100%;
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
  font-family: inherit;
}

.input:focus {
  outline: none;
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.textarea {
  resize: vertical;
  /* 与单行 input 同高：注释多数时候只有一句话，三行高的框纯占地方。
     想多写的人可以把右下角往上拉。 */
  min-height: 32px;
}

.row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.row-num {
  grid-template-columns: 72px 1fr 1fr;
}

.pair {
  display: flex;
  align-items: center;
  gap: 4px;
}

.slash {
  color: var(--text-3);
  font-size: 12px;
}

.info {
  margin-top: 4px;
  border-top: 1px solid var(--border);
  padding-top: 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.info-row {
  display: grid;
  grid-template-columns: 76px 1fr;
  gap: 8px;
  font-size: 12px;
  align-items: baseline;
}

.info-label {
  color: var(--text-3);
}

.info-path .path {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 12px;
}

.muted {
  color: var(--text-3);
}

.readonly-note {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: rgba(209, 67, 67, 0.07);
  color: var(--danger);
  font-size: 12px;
}

.warnings {
  margin-top: 4px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: rgba(214, 150, 0, 0.08);
  color: var(--text-2);
  font-size: 12px;
}

.warn-title {
  margin: 0 0 4px;
  font-weight: 600;
}

.warn-item {
  margin: 0;
}
</style>
