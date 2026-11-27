<script setup>
import { computed, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { useLibraryStore } from "@/stores/library";

defineProps({
  disabled: { type: Boolean, default: false },
});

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

watch(
  () => store.lyrics,
  (value) => {
    // 只在歌词对象整体替换时回填，避免用户输入过程中被覆盖。
    text.value = value?.text ?? "";
  },
  { immediate: true }
);

const timed = computed(() => /\d+:\d+/.test(text.value));
const exportEncodings = [
  { value: "utf-8", label: "UTF-8" },
  { value: "utf-8-bom", label: "UTF-8 BOM" },
  { value: "utf-16le", label: "UTF-16 LE" },
  { value: "utf-16be", label: "UTF-16 BE" },
];
const exportEncoding = ref("utf-8");

const dirty = computed(() => (text.value ?? "") !== (lyrics.value?.text ?? ""));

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
}

async function runOffset() {
  const ms = Number.parseInt(offsetMs.value, 10);
  if (!Number.isFinite(ms) || ms === 0) return;
  const res = await store.offsetLyrics(text.value, ms);
  if (!res) return;
  text.value = res.text ?? "";
  lastReport.value = res.clamped ? `已偏移，${res.clamped} 行被钳到 0 秒` : "已偏移";
}

async function save() {
  await store.saveLyrics(text.value);
}

async function importFile() {
  const res = await store.importLyrics();
  if (res) lastReport.value = `已导入，识别编码：${res.encoding}`;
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
      :placeholder="t('lyrics.placeholder')"
    ></textarea>

    <div class="row">
      <button class="button" :disabled="disabled || loading" @click="importFile">
        {{ t("lyrics.import") }}
      </button>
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
      <div class="row">
        <button class="button" :disabled="!text" @click="runClean">{{ t("lyrics.applyClean") }}</button>
        <div class="offset">
          <input v-model.number="offsetMs" class="input mono" type="number" step="100" />
          <span class="unit">ms</span>
          <button class="button" :disabled="!text" @click="runOffset">{{ t("lyrics.applyOffset") }}</button>
        </div>
      </div>
      <p v-if="lastReport" class="report">{{ lastReport }}</p>
    </section>

    <div class="footer">
      <span class="hint">{{ t("lyrics.writeHint") }}</span>
      <button class="button button-primary" :disabled="disabled || !dirty" @click="save">
        {{ t("lyrics.write") }}
      </button>
    </div>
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

.footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  border-top: 1px solid var(--border);
  padding-top: 8px;
}

.hint {
  font-size: 11px;
  color: var(--text-3);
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

.button-primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}

.button-primary:hover:not(:disabled) {
  background: var(--accent-hover);
  border-color: var(--accent-hover);
  color: #fff;
}

.button:disabled {
  opacity: 0.5;
  cursor: default;
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
}
</style>
