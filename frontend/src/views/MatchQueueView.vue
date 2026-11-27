<script setup>
import { computed, onMounted, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";

import { useLibraryStore } from "@/stores/library";
import { useMatchStore } from "@/stores/match";

const { t } = useI18n();
const router = useRouter();
const store = useMatchStore();
const lib = useLibraryStore();

const row = computed(() => store.current);
const report = computed(() => store.report);
const candidates = computed(() => row.value?.candidates ?? []);

const percent = (score) => `${Math.round((score || 0) * 100)}%`;

watch(
  () => [store.queueIndex, store.queue.length],
  async () => {
    if (!row.value) return;
    await store.loadRowCandidates(row.value);
  },
  { immediate: true }
);

onMounted(async () => {
  if (store.providers.length === 0) await store.loadProviders();
});

function statusText(status) {
  const map = {
    pending: t("queue.statusPending"),
    applied: t("queue.statusApplied"),
    skipped: t("queue.statusSkipped"),
    noCandidate: t("queue.statusNoCandidate"),
    failed: t("queue.statusFailed"),
  };
  return map[status] || status;
}

async function pick(candidateId) {
  if (!row.value) return;
  await store.previewQueueCandidate(row.value, candidateId);
}

async function applyAndNext() {
  if (!row.value || !store.previewId) return;
  // applyToCurrent 内部会把这一行标成已应用并跳到下一条待处理，
  // 这里只负责清掉选中态，避免下一条沿用上一条的候选。
  await store.applyToCurrent(store.previewId);
  store.previewId = "";
  store.preview = null;
  if (store.current) await store.loadRowCandidates(store.current);
}

async function skip() {
  store.markCurrent("skipped");
  store.previewId = "";
  store.preview = null;
  if (store.current) await store.loadRowCandidates(store.current);
}

// appliedIds 只包含真正应用过的行：队列里可能还混着"无候选""已跳过"，
// 拿整个选中集合去保存会把没改动的文件也重写一遍。
const appliedIds = computed(() => store.queue.filter((r) => r.applied).map((r) => r.trackId));

async function saveAll() {
  if (appliedIds.value.length === 0) return;
  await lib.saveIds(appliedIds.value);
}
</script>

<template>
  <div class="page">
    <header class="head">
      <div>
        <h1 class="title">{{ t("queue.title") }}</h1>
        <p class="sub">
          {{ t("queue.sub", { done: store.queueDone, total: store.queue.length }) }}
        </p>
      </div>
      <div class="head-actions">
        <button class="button" @click="router.push('/library')">{{ t("queue.back") }}</button>
        <button class="button" :disabled="store.queueRemaining === 0" @click="store.nextPending()">
          {{ t("queue.nextPending") }}
        </button>
        <button class="button" :disabled="appliedIds.length === 0 || lib.saving" @click="saveAll">
          {{ t("queue.saveAll") }}
        </button>
      </div>
    </header>

    <p v-if="store.error" class="banner banner-error" @click="store.error = ''">{{ store.error }}</p>

    <section v-if="store.queue.length === 0" class="empty">
      <p>{{ t("queue.empty") }}</p>
      <button class="button button-primary" @click="router.push('/library')">
        {{ t("queue.goLibrary") }}
      </button>
    </section>

    <template v-else>
      <div class="summary">
        <span>{{ t("queue.total", { n: report.total }) }}</span>
        <span class="sep">/</span>
        <span class="ok">{{ t("queue.matched", { n: report.matched }) }}</span>
        <span class="sep">/</span>
        <span class="warn">{{ t("queue.noCandidate", { n: report.noCandidate }) }}</span>
        <span v-if="report.cancelled" class="sep">/</span>
        <span v-if="report.cancelled" class="warn">{{ t("queue.cancelled") }}</span>
        <span v-if="report.failed?.length" class="failures">
          {{ t("queue.failedProviders") }}:
          <span v-for="f in report.failed" :key="f.providerId + f.code" class="failure">
            {{ f.providerName || f.providerId }}（{{ f.reason }}<template v-if="f.count > 1">×{{ f.count }}</template>）
          </span>
        </span>
      </div>

      <div class="columns">
        <ul class="rows">
          <li
            v-for="(item, index) in store.queue"
            :key="item.trackId"
            class="row"
            :class="{ on: index === store.queueIndex, [item.status]: true }"
            @click="store.goTo(index)"
          >
            <span class="dot" :class="item.status"></span>
            <span class="row-text">
              <span class="row-title">{{ item.title }}</span>
              <span class="row-artist">{{ item.artist || t("meta.unknown") }}</span>
            </span>
            <span class="row-count">{{ item.candidateCount }}</span>
            <span class="row-status">{{ statusText(item.status) }}</span>
          </li>
        </ul>

        <div class="detail">
          <template v-if="row">
            <div class="detail-head">
              <span class="detail-title">{{ row.title }}</span>
              <span class="detail-meta">{{ row.artist }}</span>
            </div>

            <p v-if="candidates.length === 0" class="hint">{{ t("queue.noCandidateHint") }}</p>

            <ul v-else class="candidate-list">
              <li
                v-for="c in candidates"
                :key="c.id"
                class="candidate"
                :class="{ on: store.previewId === c.id }"
                @click="pick(c.id)"
              >
                <div class="cand-main">
                  <span class="cand-title">{{ c.title }}</span>
                  <span class="cand-sub">{{ c.artist }} · {{ c.album || t("meta.unknown") }}</span>
                </div>
                <div class="cand-side">
                  <span class="score">{{ percent(c.score) }}</span>
                  <span class="src">{{ c.providerName }}</span>
                </div>
              </li>
            </ul>

            <div v-if="store.preview" class="preview">
              <div v-if="store.preview.cover?.base64" class="cover">
                <img :src="`data:${store.preview.cover.mime || 'image/jpeg'};base64,${store.preview.cover.base64}`" alt="" />
              </div>
              <div class="preview-tags">
                <p class="preview-title">{{ store.preview.tags?.title || "—" }}</p>
                <p class="preview-line">{{ store.preview.tags?.artist }} · {{ store.preview.tags?.album }}</p>
                <p v-if="store.preview.lyrics?.text" class="preview-lyrics">
                  {{ store.preview.lyrics.text.split("\n").slice(0, 6).join("\n") }}
                </p>
              </div>
            </div>

            <div class="detail-actions">
              <button class="button" @click="skip()">{{ t("queue.skip") }}</button>
              <button class="button button-primary" :disabled="!store.previewId" @click="applyAndNext">
                {{ t("queue.applyNext") }}
              </button>
            </div>
          </template>

          <p v-else class="hint">{{ t("queue.done") }}</p>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.page {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px;
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
}

.head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex: none;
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

.head-actions {
  display: flex;
  gap: 8px;
}

.summary {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
  color: var(--text-2);
  padding: 7px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
}

.ok {
  color: var(--ok);
}

.warn {
  color: var(--warn);
}

.failures {
  display: inline-flex;
  gap: 6px;
  flex-wrap: wrap;
  color: var(--text-3);
}

.failure {
  color: var(--danger, #c0392b);
}

.columns {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 320px minmax(0, 1fr);
  gap: 12px;
}

.rows {
  list-style: none;
  margin: 0;
  padding: 6px;
  overflow: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.row {
  display: grid;
  grid-template-columns: 8px minmax(0, 1fr) 28px 62px;
  align-items: center;
  gap: 6px;
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  cursor: pointer;
  font-size: 12px;
}

.row:hover {
  background: var(--surface-2);
}

.row.on {
  background: var(--accent-soft);
}

.row-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.row-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.row-artist {
  color: var(--text-3);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.row-count {
  text-align: right;
  color: var(--text-3);
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 11px;
}

.row-status {
  text-align: right;
  font-size: 10px;
  color: var(--text-3);
}

.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--text-3);
}

.dot.applied {
  background: var(--ok);
}

.dot.skipped {
  background: var(--warn);
}

.dot.failed {
  background: var(--danger, #c0392b);
}

.detail {
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  padding: 10px 12px;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
}

.detail-head {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.detail-title {
  font-weight: 600;
  font-size: 14px;
}

.detail-meta {
  font-size: 12px;
  color: var(--text-3);
}

.candidate-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.candidate {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  padding: 7px 9px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  cursor: pointer;
}

.candidate:hover {
  border-color: var(--border-strong);
}

.candidate.on {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}

.cand-main {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.cand-title {
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cand-sub {
  font-size: 11px;
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cand-side {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  flex: none;
}

.score {
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 11px;
  color: var(--accent);
}

.src {
  font-size: 10px;
  color: var(--text-3);
}

.preview {
  display: flex;
  gap: 10px;
  border-top: 1px solid var(--border);
  padding-top: 8px;
}

.cover img {
  width: 96px;
  height: 96px;
  object-fit: cover;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
}

.preview-tags {
  min-width: 0;
}

.preview-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
}

.preview-line {
  margin: 3px 0;
  font-size: 12px;
  color: var(--text-2);
}

.preview-lyrics {
  margin: 4px 0 0;
  font-size: 11px;
  line-height: 1.5;
  color: var(--text-3);
  white-space: pre-wrap;
  max-height: 96px;
  overflow: hidden;
}

.detail-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: auto;
}

.hint {
  color: var(--text-3);
  font-size: 13px;
}

.empty {
  flex: 1;
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 12px;
  color: var(--text-2);
  font-size: 13px;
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

.sep {
  opacity: 0.5;
}
</style>
