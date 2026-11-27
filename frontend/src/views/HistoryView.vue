<script setup>
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";

import { useHistoryStore } from "@/stores/history";

const { t } = useI18n();
const router = useRouter();
const store = useHistoryStore();

const stats = computed(() => store.stats);

function formatBytes(bytes) {
  if (!bytes) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = bytes;
  let i = 0;
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024;
    i += 1;
  }
  return `${value >= 100 || i === 0 ? Math.round(value) : value.toFixed(1)} ${units[i]}`;
}

function formatTime(ms) {
  if (!ms) return "—";
  const d = new Date(ms);
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// 文件名只显示最后一段：完整路径太长，列表里看不出来是哪首歌。
function baseName(path) {
  if (!path) return "—";
  const parts = path.split(/[\\/]/);
  return parts[parts.length - 1] || path;
}

onMounted(async () => {
  await store.load();
});
</script>

<template>
  <div class="page">
    <header class="head">
      <div>
        <h1 class="title">{{ t("history.title") }}</h1>
        <p class="sub">{{ t("history.sub") }}</p>
      </div>
      <div class="head-actions">
        <button class="button" @click="router.push('/library')">{{ t("history.back") }}</button>
        <button class="button" :disabled="store.items.length === 0" @click="store.clear()">
          {{ t("history.clearAll") }}
        </button>
      </div>
    </header>

    <p v-if="store.error" class="banner banner-error" @click="store.error = ''">{{ store.error }}</p>
    <p v-else-if="store.notice" class="banner banner-ok" @click="store.notice = null">
      {{ t(store.notice.key, store.notice.params) }}
    </p>

    <section class="usage">
      <div class="usage-text">
        <span class="usage-main">
          {{ t("history.usage", { used: formatBytes(stats.totalBytes), limit: formatBytes(stats.limitBytes) }) }}
        </span>
        <span class="usage-detail">
          {{ t("history.usageDetail", { n: stats.batches, m: stats.snapshots }) }}
        </span>
      </div>
      <div class="bar"><span class="bar-fill" :style="{ width: `${store.usedPercent}%` }"></span></div>
    </section>

    <p v-if="store.loading" class="hint">{{ t("history.loading") }}</p>
    <p v-else-if="store.items.length === 0" class="hint">{{ t("history.empty") }}</p>

    <ul v-else class="batches">
      <li v-for="b in store.items" :key="b.id" class="batch">
        <div class="batch-head" @click="store.toggleBatch(b.id)">
          <span class="batch-time">{{ formatTime(b.createdAt) }}</span>
          <span class="batch-op">{{ t(`history.op.${b.op}`) }}</span>
          <span class="batch-hint">{{ b.trackHint || b.note || t("history.unknownTrack") }}</span>
          <span class="batch-count">{{ t("history.count", { n: b.count }) }}</span>
          <span class="chevron">{{ store.openBatchId === b.id ? "▾" : "▸" }}</span>
        </div>

        <div v-if="store.openBatchId === b.id" class="batch-body">
          <p v-if="store.itemsLoading" class="hint">{{ t("history.loading") }}</p>
          <table v-else class="items">
            <thead>
              <tr>
                <th>{{ t("history.colFile") }}</th>
                <th>{{ t("field.title") }}</th>
                <th>{{ t("field.artist") }}</th>
                <th>{{ t("history.colMedia") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in store.openItems" :key="item.id" :class="{ missing: item.missing }">
                <td class="mono" :title="item.path">
                  {{ baseName(item.path) }}
                  <span v-if="item.missing" class="tag-missing">{{ t("history.missing") }}</span>
                </td>
                <td>{{ item.tags.title || "—" }}</td>
                <td>{{ item.tags.artist || "—" }}</td>
                <td class="media">
                  <span v-if="item.hasCover" class="tag">{{ t("match.hasCover") }} {{ formatBytes(item.coverSize) }}</span>
                  <span v-if="item.hasLyrics" class="tag">{{ t("match.hasLyrics") }} {{ item.lyricsLen }}</span>
                  <span v-if="!item.captured" class="tag tag-off">{{ t("history.fieldsOnly") }}</span>
                </td>
              </tr>
            </tbody>
          </table>

          <div class="batch-actions">
            <button class="button" @click="store.remove(b.id)">{{ t("history.delete") }}</button>
            <button class="button button-primary" :disabled="store.restoring" @click="store.restore(b.id)">
              {{ store.restoring ? t("history.restoring") : t("history.restore") }}
            </button>
          </div>
          <p class="note">{{ t("history.restoreNote") }}</p>
        </div>
      </li>
    </ul>

    <div v-if="store.hasMore" class="more">
      <button class="button" :disabled="store.loadingMore" @click="store.loadMore()">
        {{ store.loadingMore ? t("history.loading") : t("history.loadMore") }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.page {
  height: 100%;
  overflow: auto;
  padding: 14px 18px 24px;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-width: 980px;
}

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

.head-actions {
  display: flex;
  gap: 8px;
}

.usage {
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  padding: 8px 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.usage-text {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--text-2);
}

.usage-detail {
  color: var(--text-3);
}

.bar {
  height: 4px;
  border-radius: 999px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  overflow: hidden;
}

.bar-fill {
  display: block;
  height: 100%;
  background: var(--accent);
}

.batches {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.batch {
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  overflow: hidden;
}

.batch-head {
  display: grid;
  grid-template-columns: 130px 70px minmax(0, 1fr) 80px 20px;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  font-size: 12px;
  cursor: pointer;
}

.batch-head:hover {
  background: var(--surface-2);
}

.batch-time {
  font-family: "Cascadia Mono", "Consolas", monospace;
  color: var(--text-2);
}

.batch-op {
  font-size: 10px;
  color: var(--accent);
  border: 1px solid var(--accent);
  border-radius: 999px;
  padding: 0 6px;
  text-align: center;
}

.batch-hint {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
}

.batch-count {
  text-align: right;
  color: var(--text-3);
}

.chevron {
  text-align: right;
  color: var(--text-3);
}

.batch-body {
  border-top: 1px solid var(--border);
  padding: 8px 10px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.items {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}

.items th {
  text-align: left;
  font-weight: 500;
  color: var(--text-3);
  padding: 3px 6px;
  border-bottom: 1px solid var(--border);
}

.items td {
  padding: 3px 6px;
  border-bottom: 1px dashed var(--border);
  max-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.items tr.missing td {
  color: var(--text-3);
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
}

.media {
  display: flex;
  gap: 4px;
}

.tag {
  font-size: 10px;
  padding: 0 5px;
  border-radius: 999px;
  border: 1px solid var(--border);
  color: var(--text-2);
}

.tag-off {
  color: var(--warn);
  border-color: var(--warn);
}

.tag-missing {
  margin-left: 4px;
  font-size: 10px;
  color: var(--warn);
}

.batch-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.note {
  margin: 0;
  font-size: 11px;
  color: var(--text-3);
  text-align: right;
}

.hint {
  color: var(--text-3);
  font-size: 13px;
  margin: 8px 0;
}

.more {
  display: flex;
  justify-content: center;
}

.button {
  padding: 5px 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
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

.banner-ok {
  background: var(--accent-soft, rgba(70, 130, 220, 0.12));
  color: var(--accent);
}
</style>
