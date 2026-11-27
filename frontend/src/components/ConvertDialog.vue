<script setup>
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { useLibraryStore } from "@/stores/library";

const props = defineProps({
  open: { type: Boolean, default: false },
  ids: { type: Array, default: () => [] },
});
const emit = defineEmits(["close"]);

const { t } = useI18n();
const store = useLibraryStore();

const direction = ref("s2t");
const previewing = ref(false);
const applying = ref(false);
const preview = ref(null);

const DIRECTIONS = [
  { value: "s2t", labelKey: "convert.s2t" },
  { value: "t2s", labelKey: "convert.t2s" },
  { value: "s2tw", labelKey: "convert.s2tw" },
  { value: "tw2s", labelKey: "convert.tw2s" },
];

const targetCount = computed(() => props.ids.length);
const rows = computed(() => preview.value?.items ?? []);
const changedCount = computed(() => rows.value.length);
const skipped = computed(() => preview.value?.skipped ?? []);

watch(
  () => props.open,
  (open) => {
    if (!open) return;
    preview.value = null;
    direction.value = "s2t";
  }
);

// 换方向后旧预览立刻作废：留着会让用户对着 s2t 的结果点 t2s 的应用。
watch(direction, () => {
  preview.value = null;
});

async function runPreview() {
  previewing.value = true;
  try {
    preview.value = await store.convertTags(props.ids, direction.value, true);
  } finally {
    previewing.value = false;
  }
}

async function apply() {
  applying.value = true;
  try {
    const res = await store.convertTags(props.ids, direction.value, false);
    if (res) {
      store.notice = { key: "convert.applied", params: { n: res.appliedCount ?? 0 } };
      if (store.activeId) await store.openDetail(store.activeId);
      emit("close");
    }
  } finally {
    applying.value = false;
  }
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
          <h2 class="dialog-title">{{ t("convert.title") }}</h2>
          <p class="dialog-sub">{{ t("convert.sub", { n: targetCount }) }}</p>
        </div>
        <button class="icon-button" @click="close">×</button>
      </header>

      <div class="body">
        <div class="controls">
          <label class="inline">
            <span>{{ t("convert.direction") }}</span>
            <select v-model="direction" class="select">
              <option v-for="d in DIRECTIONS" :key="d.value" :value="d.value">{{ t(d.labelKey) }}</option>
            </select>
          </label>
          <button class="button" :disabled="previewing" @click="runPreview">
            {{ previewing ? t("convert.previewing") : t("convert.preview") }}
          </button>
        </div>

        <p class="note">{{ t("convert.note") }}</p>

        <p v-if="preview && changedCount === 0" class="hint">{{ t("convert.noChange") }}</p>

        <table v-if="changedCount > 0" class="preview">
          <thead>
            <tr>
              <th>{{ t("convert.field") }}</th>
              <th>{{ t("convert.before") }}</th>
              <th>{{ t("convert.after") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, i) in rows" :key="`${row.id}-${row.field}-${i}`">
              <td class="field">{{ t(`field.${row.field}`) }}</td>
              <td class="before">{{ row.before || "—" }}</td>
              <td class="after">{{ row.after || "—" }}</td>
            </tr>
          </tbody>
        </table>

        <p v-if="skipped.length" class="hint warn">
          {{ t("convert.skipped", { n: skipped.length }) }}：{{ skipped[0].reason }}
        </p>
      </div>

      <footer class="dialog-foot">
        <span class="counter">{{ t("convert.changed", { n: changedCount }) }}</span>
        <div class="foot-actions">
          <button class="button" @click="close">{{ t("convert.cancel") }}</button>
          <button class="button button-primary" :disabled="changedCount === 0 || applying" @click="apply">
            {{ applying ? t("convert.applying") : t("convert.apply") }}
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
  width: min(720px, 100%);
  max-height: 86vh;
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
  padding: 14px 18px 12px;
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

.body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px 18px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.controls {
  display: flex;
  align-items: center;
  gap: 10px;
}

.inline {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-2);
}

.select {
  padding: 5px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
}

.note,
.hint {
  margin: 0;
  font-size: 11px;
  color: var(--text-3);
  line-height: 1.6;
}

.hint.warn {
  color: var(--warn);
}

.preview {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}

.preview th {
  text-align: left;
  font-weight: 500;
  color: var(--text-3);
  padding: 4px 6px;
  border-bottom: 1px solid var(--border);
}

.preview td {
  padding: 4px 6px;
  border-bottom: 1px dashed var(--border);
  word-break: break-all;
}

.field {
  color: var(--text-2);
  white-space: nowrap;
  width: 88px;
}

.before {
  color: var(--text-3);
}

.after {
  color: var(--accent);
}

.dialog-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 18px;
  border-top: 1px solid var(--border);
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
  font-size: 13px;
}

.button-primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}

.button:disabled {
  opacity: 0.55;
  cursor: default;
}
</style>
