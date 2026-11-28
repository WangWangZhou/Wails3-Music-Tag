<script setup>
import { computed, onBeforeUnmount, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import SplitImport from "@/components/SplitImport.vue";
import { useLibraryStore } from "@/stores/library";

const props = defineProps({
  disabled: { type: Boolean, default: false },
});

// 网络导入要打开匹配面板，这个能力在 LibraryView 手里，逐层往上抛。
const emit = defineEmits(["quick-media"]);

const { t } = useI18n();
const store = useLibraryStore();

const text = ref("");
const offsetMs = ref(0);
const lastReport = ref("");
const ops = reactive({
  reorder: true,
  dropEmpty: true,
  dropHeader: false,
  stripTime: false,
});

const lyrics = computed(() => store.lyrics);
const loading = computed(() => store.lyricsLoading);

// ---------- 自动暂存 ----------
// 导入、清洗、偏移、手改一律只写内存暂存区（SetLyrics），仍要在主界面点保存才落盘。
// 不设「暂存歌词」按钮：它反而让人以为不点就不生效。
let saveTimer = null;

function clearSaveTimer() {
  if (saveTimer) {
    clearTimeout(saveTimer);
    saveTimer = null;
  }
}

// 与 store 里已有的内容一致就跳过：回填、清洗后重复调一次后端没有意义。
async function flushSave(id = store.activeId) {
  clearSaveTimer();
  if (props.disabled) return;
  if (text.value === (store.lyrics?.text ?? "")) return;
  await store.saveLyrics(text.value, id, false);
}

// 输入停 600ms 才落暂存：逐字打会连续发 IPC，长歌词时传输量也不小。
watch(text, () => {
  if (props.disabled) return;
  // 回填、导入后内容与后端一致，不需要再存一次。
  if (text.value === (store.lyrics?.text ?? "")) return;
  clearSaveTimer();
  saveTimer = setTimeout(() => flushSave(), 600);
});

// 换歌前把上一首没落暂存的编辑写回去。此时 activeId 已经变了，
// 必须显式传旧 id，否则会把上一首的内容写进新歌。
watch(
  () => store.activeId,
  (id, oldId) => {
    if (!oldId || props.disabled) return;
    if (text.value === (store.lyrics?.text ?? "")) return;
    store.saveLyrics(text.value, oldId, false);
  }
);

// 只在换歌时回填。自动暂存会让 store.lyrics 频繁变化，
// 跟着每次变化回填会把用户正在输入的内容盖成保存前的快照。
watch(
  () => store.lyricsFor,
  () => {
    clearSaveTimer();
    text.value = store.lyrics?.text ?? "";
  },
  { immediate: true }
);

onBeforeUnmount(() => flushSave());

const timed = computed(() => /\d+:\d+/.test(text.value));
const exportEncodings = [
  { value: "utf-8", label: "UTF-8" },
  { value: "utf-8-bom", label: "UTF-8 BOM" },
  { value: "utf-16le", label: "UTF-16 LE" },
  { value: "utf-16be", label: "UTF-16 BE" },
];
const exportEncoding = ref("utf-8");

// 清洗与偏移的结果要立刻落暂存，不能等防抖：用户下一步可能就是去点保存。
async function runClean() {
  const picked = Object.entries(ops)
    .filter(([, on]) => on)
    .map(([key]) => key);
  if (picked.length === 0) {
    lastReport.value = t("lyrics.pickOneOp");
    return;
  }
  const res = await store.cleanLyrics(text.value, picked);
  if (!res) return;
  text.value = res.text ?? "";
  const parts = [];
  if (res.reordered) parts.push("已按时间重排");
  if (res.emptyGone) parts.push(`删除空行 ${res.emptyGone}`);
  if (res.headerGone) parts.push(`删除头部标签 ${res.headerGone}`);
  lastReport.value = parts.join("，") || "内容未变化";
  await flushSave();
}

async function runOffset() {
  const ms = Number.parseInt(offsetMs.value, 10);
  if (!Number.isFinite(ms) || ms === 0) return;
  const res = await store.offsetLyrics(text.value, ms);
  if (!res) return;
  text.value = res.text ?? "";
  lastReport.value = res.clamped ? `已偏移，${res.clamped} 行被钳到 0 秒` : "已偏移";
  await flushSave();
}

// 主段：自动吃同目录同名 .lrc。导入本身只读文件，仍要显式落一次暂存。
async function importSibling() {
  const res = await store.importSiblingLyrics();
  if (!res?.text) return;
  text.value = res.text;
  // importSiblingLyrics 只把文本塞进 store.lyrics，没走后端暂存，
  // 所以这里必须直接用 saveLyrics，不能靠 flushSave 的"内容一致就跳过"。
  await store.saveLyrics(res.text, undefined, false);
  const name = res.path ? res.path.split(/[\\/]/).pop() : "";
  lastReport.value = name ? `已导入同目录歌词：${name}` : "已导入同目录歌词";
}

async function importFile() {
  const res = await store.importLyrics();
  if (!res) return;
  text.value = res.text ?? "";
  await store.saveLyrics(text.value, undefined, false);
  lastReport.value = `已导入，识别编码：${res.encoding}`;
}

function exportFile(encoding) {
  const track = store.detail?.track;
  const base = (track?.fileName ?? "lyrics").replace(/\.[^.]+$/, "");
  store.exportLyrics(encoding, undefined, `${base}.lrc`);
}
</script>

<template>
  <div class="lyrics-panel">
    <div class="status">
      <span class="badge" :class="timed ? 'ok' : ''">
        {{ timed ? t("lyrics.timed") : t("lyrics.plain") }}
      </span>
      <span v-if="lyrics?.source" class="meta">{{ t("lyrics.source") }}：{{ lyrics.source }}</span>
      <span v-if="lyrics?.encoding" class="meta">{{ lyrics.encoding }}</span>
      <span v-if="lyrics?.staged" class="badge warn">{{ t("media.staged") }}</span>
      <span class="meta">{{ t("lyrics.chars", { n: text.length }) }}</span>
    </div>

    <textarea
      v-model="text"
      class="editor-area"
      spellcheck="false"
      :disabled="disabled"
      :placeholder="t('lyrics.placeholder')"
      @blur="flushSave()"
    ></textarea>

    <div class="row">
      <SplitImport
        :disabled="disabled || loading"
        :label="t('lyrics.import')"
        :title="t('lib.lyricAutoHint')"
        @primary="importSibling"
        @local="importFile"
        @network="emit('quick-media')"
      />
      <button class="button" :disabled="loading || !text" @click="exportFile(exportEncoding)">
        {{ t("lyrics.export") }}
      </button>
      <select v-model="exportEncoding" class="select">
        <option v-for="e in exportEncodings" :key="e.value" :value="e.value">{{ e.label }}</option>
      </select>
    </div>

    <section class="tools">
      <p class="tools-title">{{ t("lyrics.clean") }}</p>
      <div class="checks">
        <label><input v-model="ops.reorder" type="checkbox" />{{ t("lyrics.opReorder") }}</label>
        <label><input v-model="ops.dropEmpty" type="checkbox" />{{ t("lyrics.opDropEmpty") }}</label>
        <label><input v-model="ops.dropHeader" type="checkbox" />{{ t("lyrics.opDropHeader") }}</label>
        <label><input v-model="ops.stripTime" type="checkbox" />{{ t("lyrics.opStripTime") }}</label>
      </div>
      <!-- 清洗与偏移是两件事，各占一行：放在一起时长按钮和输入框会互相挤压。 -->
      <div class="row">
        <button class="button" :disabled="disabled || !text" @click="runClean">
          {{ t("lyrics.applyClean") }}
        </button>
      </div>
      <div class="row">
        <div class="offset">
          <input v-model.number="offsetMs" class="input mono" type="number" step="100" />
          <span class="unit">ms</span>
          <button class="button" :disabled="disabled || !text" @click="runOffset">
            {{ t("lyrics.applyOffset") }}
          </button>
        </div>
      </div>
      <p v-if="lastReport" class="report">{{ lastReport }}</p>
    </section>
  </div>
</template>

<style scoped>
.lyrics-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
  flex: 1;
}

.status {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--text-3);
  flex-wrap: wrap;
}

.badge {
  padding: 2px 6px;
  border-radius: 4px;
  border: 1px solid var(--border);
  color: var(--text-3);
}

.badge.ok {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft);
}

.badge.warn {
  border-color: var(--accent);
  color: var(--accent);
}

.editor-area {
  flex: 1;
  min-height: 180px;
  width: 100%;
  padding: 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 12px;
  line-height: 1.7;
  resize: vertical;
}

.editor-area:focus {
  outline: none;
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.editor-area:disabled {
  color: var(--text-3);
  background: var(--surface-2);
  cursor: default;
}

.row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.tools {
  border-top: 1px solid var(--border);
  padding-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.tools-title {
  margin: 0;
  font-size: 11px;
  color: var(--text-3);
}

.checks {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 4px;
  font-size: 12px;
}

.checks label {
  display: flex;
  align-items: center;
  gap: 4px;
}

.offset {
  display: flex;
  align-items: center;
  gap: 4px;
}

.input {
  width: 88px;
  padding: 5px 6px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
}

.unit {
  font-size: 11px;
  color: var(--text-3);
}

.select {
  padding: 5px 6px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
}

.report {
  margin: 0;
  font-size: 11px;
  color: var(--text-2);
}

.button {
  padding: 6px 10px;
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

.button:disabled {
  opacity: 0.5;
  cursor: default;
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
}
</style>
