<script setup>
import { computed, reactive, watch } from "vue";
import { useI18n } from "vue-i18n";

import { useLibraryStore } from "@/stores/library";

const props = defineProps({
  open: { type: Boolean, default: false },
  count: { type: Number, default: 0 },
});
const emit = defineEmits(["close"]);

const { t } = useI18n();
const store = useLibraryStore();

// 字段清单与后端 FieldPatch 一一对应。type 决定空值语义：
// 文本空串表示"清空"，数字 0 表示"未设置"。
//
// 标题不在这里：批量填标题几乎必然把整批曲目写成同一个名字，
// 属于"一按就毁一批数据"的操作。单条标题请用编辑面板或重命名。
const FIELDS = [
  { key: "artist", labelKey: "lib.colArtist", type: "text" },
  { key: "album", labelKey: "lib.album", type: "text" },
  { key: "albumArtist", labelKey: "lib.albumArtist", type: "text" },
  { key: "composer", labelKey: "lib.composer", type: "text" },
  { key: "genre", labelKey: "lib.genre", type: "text" },
  { key: "comment", labelKey: "lib.comment", type: "text" },
  { key: "year", labelKey: "lib.year", type: "num" },
  { key: "trackNumber", labelKey: "lib.track", type: "num" },
  { key: "trackTotal", labelKey: "lib.trackTotal", type: "num" },
  { key: "discNumber", labelKey: "lib.disc", type: "num" },
  { key: "discTotal", labelKey: "lib.discTotal", type: "num" },
];

const picked = reactive({});

function reset() {
  for (const f of FIELDS) {
    picked[f.key] = { on: false, value: f.type === "num" ? 0 : "" };
  }
}

watch(
  () => props.open,
  (open) => {
    if (open) reset();
  },
  { immediate: true }
);

const pickedCount = computed(() => FIELDS.filter((f) => picked[f.key]?.on).length);

// 只提交被勾选的字段。未勾选的一律不进 patch，
// 这是"批量填专辑结果标题全被清空"的唯一防线。
function buildPatch() {
  const patch = {};
  for (const f of FIELDS) {
    const st = picked[f.key];
    if (!st?.on) continue;
    if (f.type === "num") {
      const n = Number.parseInt(st.value, 10);
      patch[f.key] = Number.isFinite(n) ? Math.max(0, n) : 0;
    } else {
      patch[f.key] = String(st.value ?? "");
    }
  }
  return patch;
}

async function apply() {
  if (pickedCount.value === 0) return;
  const patch = buildPatch();
  await store.applyBatchPatch(patch);
  emit("close");
}

async function clearPicked() {
  const fields = FIELDS.filter((f) => picked[f.key]?.on).map((f) => f.key);
  if (fields.length === 0) return;
  await store.clearBatchFields(fields);
  emit("close");
}

function close() {
  emit("close");
}
</script>

<template>
  <div v-if="open" class="overlay" @click.self="close">
    <section class="dialog">
      <header class="dialog-head">
        <div>
          <h2 class="dialog-title">{{ t("batch.title") }}</h2>
          <p class="dialog-sub">{{ t("batch.hint", { n: count }) }}</p>
        </div>
        <button class="icon-button" @click="close">×</button>
      </header>

      <div class="grid">
        <label v-for="f in FIELDS" :key="f.key" class="field" :class="{ on: picked[f.key]?.on }">
          <input v-model="picked[f.key].on" type="checkbox" class="check" />
          <span class="field-label">{{ t(f.labelKey) }}</span>
          <input
            v-model="picked[f.key].value"
            class="input"
            :class="{ mono: f.type === 'num' }"
            :type="f.type === 'num' ? 'number' : 'text'"
            :disabled="!picked[f.key]?.on"
            :placeholder="f.type === 'num' ? '0' : t('batch.valuePlaceholder')"
          />
        </label>
      </div>

      <p class="tip">{{ t("batch.tip") }}</p>

      <footer class="dialog-foot">
        <span class="counter">{{ t("batch.picked", { n: pickedCount }) }}</span>
        <div class="foot-actions">
          <button class="button" @click="close">{{ t("batch.cancel") }}</button>
          <button class="button danger" :disabled="pickedCount === 0" @click="clearPicked">
            {{ t("batch.clearFields") }}
          </button>
          <button class="button button-primary" :disabled="pickedCount === 0" @click="apply">
            {{ t("batch.apply") }}
          </button>
        </div>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  background: rgba(16, 20, 28, 0.42);
  display: grid;
  place-items: center;
  z-index: 60;
  padding: 24px;
}

.dialog {
  width: min(760px, 100%);
  max-height: 88vh;
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  box-shadow: 0 24px 60px rgba(16, 20, 28, 0.28);
  overflow: hidden;
}

.dialog-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 18px 12px;
  border-bottom: 1px solid var(--border);
}

.dialog-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
}

.dialog-sub {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--text-2);
}

.icon-button {
  border: none;
  background: transparent;
  color: var(--text-3);
  font-size: 20px;
  line-height: 1;
  cursor: pointer;
  padding: 2px 6px;
}

.icon-button:hover {
  color: var(--text);
}

.grid {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px 18px;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px 14px;
}

.field {
  display: grid;
  grid-template-columns: 16px 84px 1fr;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-3);
}

.field.on .field-label {
  color: var(--text);
}

.check {
  margin: 0;
}

.input {
  width: 100%;
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
}

.input:disabled {
  opacity: 0.45;
}

.input:focus {
  outline: none;
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.tip {
  margin: 0;
  padding: 0 18px 10px;
  font-size: 11px;
  color: var(--text-3);
  line-height: 1.6;
}

.dialog-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 18px;
  border-top: 1px solid var(--border);
  flex: none;
}

.counter {
  font-size: 12px;
  color: var(--text-3);
}

.foot-actions {
  display: flex;
  gap: 8px;
}

.button {
  padding: 6px 12px;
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

.danger:hover:not(:disabled) {
  border-color: var(--danger);
  color: var(--danger);
}

.button:disabled {
  opacity: 0.5;
  cursor: default;
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
}
</style>
