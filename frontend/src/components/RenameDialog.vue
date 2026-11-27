<script setup>
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RenameService } from "@backend/service";

import { useLibraryStore } from "@/stores/library";

const props = defineProps({
  open: { type: Boolean, default: false },
  ids: { type: Array, default: () => [] },
  count: { type: Number, default: 0 },
});
const emit = defineEmits(["close"]);

const { t } = useI18n();
const store = useLibraryStore();

const section = ref("rename");
const template = ref("{artist} - {title}");
const check = ref(null);
const followFiles = ref(true);
const previews = ref([]);
const renameReport = ref(null);
const busy = ref(false);

// 反解
const parseMode = ref("template");
const parseTemplate = ref("{artist} - {title}");
const pattern = ref("^(?P<artist>.+?) - (?P<title>.+)$");
const mappingsText = ref("");
const parseRows = ref([]);
const parseReport = ref(null);

const placeholders = ref([]);

RenameService.GetPlaceholders()
  .then((list) => {
    placeholders.value = list ?? [];
  })
  .catch(() => {
    placeholders.value = [];
  });

let timer = null;
watch(template, (value) => {
  if (timer) clearTimeout(timer);
  timer = setTimeout(async () => {
    try {
      check.value = await RenameService.CheckTemplate(value);
    } catch {
      check.value = null;
    }
  }, 200);
});

watch(
  () => props.open,
  (open) => {
    if (!open) return;
    previews.value = [];
    parseRows.value = [];
    renameReport.value = null;
    parseReport.value = null;
    section.value = "rename";
    RenameService.CheckTemplate(template.value)
      .then((res) => (check.value = res))
      .catch(() => (check.value = null));
  }
);

const changedCount = computed(() => previews.value.filter((p) => p.changed).length);
const skippedCount = computed(() => previews.value.filter((p) => p.skipped).length);
const conflictCount = computed(() => previews.value.filter((p) => p.conflict).length);

// 只在需要时提示"有未保存修改"：重命名用的是内存里的标签值，
// 与磁盘不一致时用户会看到"文件名是新的、标签还是旧的"。
const hasDirty = computed(() => store.stats.dirtyCount > 0);

async function runPreview() {
  if (props.ids.length === 0) return;
  busy.value = true;
  try {
    previews.value =
      (await store.previewRename({
        ids: [...props.ids],
        mode: "template",
        template: template.value,
        pattern: "",
        mappings: {},
        followFiles: followFiles.value,
      })) ?? [];
  } finally {
    busy.value = false;
  }
}

async function runRename() {
  if (previews.value.length === 0) return;
  busy.value = true;
  try {
    renameReport.value = await store.applyRename({
      ids: [...props.ids],
      mode: "template",
      template: template.value,
      pattern: "",
      mappings: {},
      followFiles: followFiles.value,
    });
    previews.value = [];
  } finally {
    busy.value = false;
  }
}

function parseMappings() {
  const out = {};
  for (const line of mappingsText.value.split("\n")) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const i = trimmed.indexOf("=");
    if (i <= 0) continue;
    const group = trimmed.slice(0, i).trim();
    const field = trimmed.slice(i + 1).trim();
    if (group && field) out[group] = field;
  }
  return out;
}

async function runParsePreview() {
  if (props.ids.length === 0) return;
  busy.value = true;
  try {
    parseRows.value =
      (await store.previewParse({
        ids: [...props.ids],
        mode: parseMode.value,
        template: parseTemplate.value,
        pattern: pattern.value,
        mappings: parseMappings(),
        followFiles: false,
      })) ?? [];
  } finally {
    busy.value = false;
  }
}

async function runParseApply() {
  if (parseRows.value.length === 0) return;
  busy.value = true;
  try {
    parseReport.value = await store.applyParse({
      ids: [...props.ids],
      mode: parseMode.value,
      template: parseTemplate.value,
      pattern: pattern.value,
      mappings: parseMappings(),
      followFiles: false,
    });
    parseRows.value = [];
  } finally {
    busy.value = false;
  }
}

function insertPlaceholder(key) {
  template.value += `{${key}}`;
}

// 解析出的字段挑主要的几个显示，避免表格过宽。
function fieldSummary(row) {
  const f = row?.fields ?? {};
  const parts = [];
  if (f.artist) parts.push(f.artist);
  if (f.title) parts.push(f.title);
  if (f.album) parts.push(f.album);
  if (f.year) parts.push(String(f.year));
  if (f.trackNumber) parts.push(`#${f.trackNumber}`);
  return parts.join(" · ");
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
          <h2 class="dialog-title">{{ section === "rename" ? t("rename.title") : t("rename.parseTitle") }}</h2>
          <p class="dialog-sub">{{ t("rename.hint", { n: count }) }}</p>
        </div>
        <button class="icon-button" @click="close">×</button>
      </header>

      <nav class="tabs">
        <button class="tab" :class="{ on: section === 'rename' }" @click="section = 'rename'">
          {{ t("rename.tabRename") }}
        </button>
        <button class="tab" :class="{ on: section === 'parse' }" @click="section = 'parse'">
          {{ t("rename.tabParse") }}
        </button>
      </nav>

      <div class="body">
        <template v-if="section === 'rename'">
          <label class="field">
            <span class="label">{{ t("rename.template") }}</span>
            <input v-model="template" class="input" spellcheck="false" />
          </label>

          <div class="chips">
            <button
              v-for="p in placeholders"
              :key="p.key"
              class="chip"
              :title="p.label"
              @click="insertPlaceholder(p.key)"
            >
              {{ "{" + p.key + "}" }}
            </button>
          </div>

          <p v-if="check" class="check" :class="{ bad: !check.ok }">
            <template v-if="check.ok">
              {{ t("rename.sample") }}：<span class="mono">{{ check.sample }}</span>
            </template>
            <template v-else>{{ check.message }}</template>
          </p>

          <label class="inline">
            <input v-model="followFiles" type="checkbox" />
            <span>{{ t("rename.follow") }}</span>
          </label>

          <p v-if="hasDirty" class="warn">{{ t("rename.dirtyWarn") }}</p>

          <div class="actions">
            <button class="button" :disabled="busy || ids.length === 0" @click="runPreview">
              {{ t("rename.preview") }}
            </button>
            <button
              class="button button-primary"
              :disabled="busy || changedCount === 0"
              @click="runRename"
            >
              {{ t("rename.apply", { n: changedCount }) }}
            </button>
          </div>

          <div v-if="previews.length" class="summary">
            <span>{{ t("rename.willChange", { n: changedCount }) }}</span>
            <span v-if="conflictCount">{{ t("rename.conflicts", { n: conflictCount }) }}</span>
            <span v-if="skippedCount">{{ t("rename.skippedCount", { n: skippedCount }) }}</span>
          </div>

          <div v-if="previews.length" class="table-wrap">
            <table class="table">
              <thead>
                <tr>
                  <th>{{ t("rename.oldName") }}</th>
                  <th>{{ t("rename.newName") }}</th>
                  <th class="narrow">{{ t("rename.state") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in previews" :key="row.id" :class="{ skipped: row.skipped }">
                  <td class="mono ellipsis" :title="row.oldName">{{ row.oldName }}</td>
                  <td class="mono ellipsis" :title="row.newName">{{ row.newName }}</td>
                  <td class="narrow">
                    <span v-if="row.skipped" class="tag danger">{{ row.skipped }}</span>
                    <span v-else-if="row.unchanged" class="tag muted">{{ t("rename.unchanged") }}</span>
                    <span v-else-if="row.conflict" class="tag warn">{{ t("rename.deduped") }}</span>
                    <span v-else class="tag ok">{{ t("rename.changed") }}</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <p v-if="renameReport" class="result">
            {{ t("rename.done", { ok: renameReport.renamed, failed: renameReport.errors?.length ?? 0 }) }}
            <span v-if="renameReport.errors?.length" class="danger-text">
              {{ renameReport.errors[0].reason }}
            </span>
          </p>
        </template>

        <template v-else>
          <div class="segmented">
            <button class="seg" :class="{ on: parseMode === 'template' }" @click="parseMode = 'template'">
              {{ t("rename.modeTemplate") }}
            </button>
            <button class="seg" :class="{ on: parseMode === 'regex' }" @click="parseMode = 'regex'">
              {{ t("rename.modeRegex") }}
            </button>
          </div>

          <label v-if="parseMode === 'template'" class="field">
            <span class="label">{{ t("rename.template") }}</span>
            <input v-model="parseTemplate" class="input" spellcheck="false" />
          </label>

          <template v-else>
            <label class="field">
              <span class="label">{{ t("rename.pattern") }}</span>
              <input v-model="pattern" class="input mono" spellcheck="false" />
            </label>
            <label class="field">
              <span class="label">{{ t("rename.mappings") }}</span>
              <textarea
                v-model="mappingsText"
                class="input area"
                rows="3"
                :placeholder="t('rename.mappingsHint')"
              ></textarea>
            </label>
          </template>

          <div class="actions">
            <button class="button" :disabled="busy || ids.length === 0" @click="runParsePreview">
              {{ t("rename.preview") }}
            </button>
            <button
              class="button button-primary"
              :disabled="busy || parseRows.length === 0"
              @click="runParseApply"
            >
              {{ t("rename.writeBack") }}
            </button>
          </div>

          <div v-if="parseRows.length" class="table-wrap">
            <table class="table">
              <thead>
                <tr>
                  <th>{{ t("rename.fileName") }}</th>
                  <th>{{ t("rename.parsed") }}</th>
                  <th class="narrow">{{ t("rename.state") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in parseRows" :key="row.id" :class="{ skipped: row.reason }">
                  <td class="mono ellipsis" :title="row.fileName">{{ row.fileName }}</td>
                  <td class="ellipsis" :title="fieldSummary(row)">{{ fieldSummary(row) || "—" }}</td>
                  <td class="narrow">
                    <span v-if="row.reason" class="tag danger">{{ row.reason }}</span>
                    <span v-else-if="row.missing?.length" class="tag warn">
                      {{ t("rename.missing", { fields: row.missing.join(",") }) }}
                    </span>
                    <span v-else class="tag ok">{{ t("rename.ok") }}</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <p v-if="parseReport" class="result">
            {{ t("rename.parseDone", { n: parseReport.dirtyCount }) }}
            <span class="muted">{{ t("rename.parseNeedSave") }}</span>
          </p>
        </template>
      </div>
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
  width: min(880px, 100%);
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

.tabs {
  display: flex;
  gap: 2px;
  padding: 0 14px;
  border-bottom: 1px solid var(--border);
}

.tab {
  padding: 8px 10px;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--text-3);
  font-size: 12px;
  cursor: pointer;
}

.tab.on {
  color: var(--accent);
  border-bottom-color: var(--accent);
}

.body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px 18px 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.label {
  font-size: 11px;
  color: var(--text-3);
}

.input {
  width: 100%;
  padding: 7px 9px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
}

.input:focus {
  outline: none;
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.area {
  resize: vertical;
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 12px;
}

.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.chip {
  padding: 2px 6px;
  border-radius: 4px;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text-2);
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 11px;
  cursor: pointer;
}

.chip:hover {
  border-color: var(--accent);
  color: var(--accent);
}

.check {
  margin: 0;
  font-size: 12px;
  color: var(--text-2);
}

.check.bad {
  color: var(--danger);
}

.inline {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-2);
}

.warn {
  margin: 0;
  padding: 7px 9px;
  border-radius: var(--radius-sm);
  background: rgba(214, 150, 0, 0.08);
  color: var(--text-2);
  font-size: 12px;
}

.actions {
  display: flex;
  gap: 8px;
}

.summary {
  display: flex;
  gap: 12px;
  font-size: 12px;
  color: var(--text-2);
}

.table-wrap {
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  overflow: hidden;
  max-height: 320px;
  overflow-y: auto;
}

.table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
  table-layout: fixed;
}

.table th {
  position: sticky;
  top: 0;
  background: var(--surface-2, var(--surface));
  text-align: left;
  font-weight: 500;
  color: var(--text-3);
  padding: 6px 8px;
  border-bottom: 1px solid var(--border);
}

.table td {
  padding: 5px 8px;
  border-bottom: 1px solid var(--border);
  color: var(--text-2);
}

.table tr.skipped td {
  color: var(--text-3);
  background: rgba(209, 67, 67, 0.04);
}

.narrow {
  width: 160px;
}

.ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tag {
  display: inline-block;
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 11px;
}

.tag.ok {
  background: rgba(31, 145, 90, 0.1);
  color: var(--ok);
}

.tag.warn {
  background: rgba(214, 150, 0, 0.12);
  color: #a86f00;
}

.tag.danger {
  background: rgba(209, 67, 67, 0.1);
  color: var(--danger);
}

.tag.muted {
  background: rgba(0, 0, 0, 0.05);
  color: var(--text-3);
}

.result {
  margin: 0;
  font-size: 12px;
  color: var(--text-2);
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.danger-text {
  color: var(--danger);
}

.segmented {
  display: inline-flex;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  overflow: hidden;
  align-self: flex-start;
}

.seg {
  padding: 5px 12px;
  border: none;
  background: var(--surface);
  color: var(--text-3);
  font-size: 12px;
  cursor: pointer;
}

.seg.on {
  background: var(--accent-soft);
  color: var(--accent);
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

.button:disabled {
  opacity: 0.5;
  cursor: default;
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
}

.muted {
  color: var(--text-3);
}
</style>
