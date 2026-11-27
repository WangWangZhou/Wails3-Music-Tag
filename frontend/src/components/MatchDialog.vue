<script setup>
import { computed, watch } from "vue";
import { useI18n } from "vue-i18n";

import { MATCH_FIELDS, useMatchStore } from "@/stores/match";

const props = defineProps({
  open: { type: Boolean, default: false },
  trackId: { type: String, default: "" },
  // 从标签页"网络封面/歌词"进来时直接落在媒体检索，
  // 不让用户先搜一遍标签候选。
  initialMedia: { type: String, default: "" },
});
const emit = defineEmits(["close"]);

const { t } = useI18n();
const store = useMatchStore();

const track = computed(() => store.activeTrack);
const preview = computed(() => store.preview);
const previewFor = computed(() => preview.value?.candidate?.id || "");

// 只展示"有差别"的字段：源返回空值不算差别，它不会被写入。
const diffs = computed(() => {
  const tags = preview.value?.tags;
  const cur = store.currentTags;
  if (!tags) return [];
  return MATCH_FIELDS.map((field) => ({
    field,
    label: t(`field.${field}`),
    from: cur?.[field] ?? "",
    to: tags[field] ?? "",
  })).filter((row) => row.to !== "" && String(row.to) !== String(row.from));
});

const coverPreview = computed(() => {
  const cover = preview.value?.cover;
  if (!cover?.base64) return "";
  return `data:${cover.mime || "image/jpeg"};base64,${cover.base64}`;
});

const lyricsPreview = computed(() => {
  const text = preview.value?.lyrics?.text || "";
  return text.split("\n").slice(0, 12).join("\n");
});

watch(
  () => [props.open, props.trackId, props.initialMedia],
  async ([open, trackId, media]) => {
    if (!open || !trackId) return;
    if (store.providers.length === 0) await store.loadProviders();
    await store.openDialog(trackId);
    if (media) await store.searchMedia(media);
  },
  { immediate: true }
);

async function close() {
  store.closeDialog();
  emit("close");
}

function scoreClass(score) {
  if (score >= 0.8) return "high";
  if (score >= 0.55) return "mid";
  return "low";
}

function percent(score) {
  return `${Math.round((score || 0) * 100)}%`;
}
</script>

<template>
  <div v-if="open" class="overlay" @click.self="close">
    <section class="dialog">
      <header class="dialog-head">
        <div class="head-text">
          <h2 class="dialog-title">{{ t("match.title") }}</h2>
          <p class="dialog-sub">
            {{ track ? `${track.artist || t("meta.unknown")} — ${track.title || track.fileName}` : trackId }}
          </p>
        </div>
        <div class="head-actions">
          <button class="button" :disabled="store.searching" @click="store.search()">
            {{ store.searching ? t("match.searching") : t("match.search") }}
          </button>
          <button class="icon-button" @click="close">×</button>
        </div>
      </header>

      <p v-if="store.error" class="banner banner-error" @click="store.error = ''">
        {{ store.error }}
      </p>

      <div class="body">
        <ul class="candidates">
          <li v-if="!store.searched" class="empty-row">{{ t("match.notSearched") }}</li>
          <li v-else-if="store.candidates.length === 0" class="empty-row">
            {{ t("match.noCandidate") }}
          </li>
          <li
            v-for="c in store.candidates"
            :key="c.id"
            class="candidate"
            :class="{ on: store.previewId === c.id }"
            @click="store.previewCandidate(c.id)"
          >
            <div class="cand-head">
              <span class="cand-title">{{ c.title }}</span>
              <span class="score" :class="scoreClass(c.score)">{{ percent(c.score) }}</span>
            </div>
            <div class="cand-meta">
              <span>{{ c.artist || t("meta.unknown") }}</span>
              <span v-if="c.album" class="sep">/</span>
              <span v-if="c.album">{{ c.album }}</span>
              <span v-if="c.year" class="sep">/</span>
              <span v-if="c.year">{{ c.year }}</span>
            </div>
            <div class="cand-tags">
              <span class="tag">{{ c.providerName }}</span>
              <span v-if="c.hasCover" class="tag tag-cover">{{ t("match.hasCover") }}</span>
              <span v-if="c.hasLyrics" class="tag tag-lyrics">{{ t("match.hasLyrics") }}</span>
              <span v-if="c.provenance?.length > 1" class="tag tag-more">
                +{{ c.provenance.length - 1 }}
              </span>
            </div>
          </li>
        </ul>

        <div class="preview">
          <p v-if="store.previewLoading" class="preview-hint">{{ t("match.loadingDetail") }}</p>
          <p v-else-if="!preview" class="preview-hint">{{ t("match.pickCandidate") }}</p>

          <template v-else>
            <div v-if="coverPreview" class="cover-box">
              <img :src="coverPreview" :alt="t('match.coverPreview')" />
              <span class="cover-size">{{ Math.round((preview.cover?.size || 0) / 1024) }} KB</span>
            </div>

            <table v-if="diffs.length" class="diff">
              <thead>
                <tr>
                  <th>{{ t("match.field") }}</th>
                  <th>{{ t("match.current") }}</th>
                  <th>{{ t("match.incoming") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in diffs" :key="row.field" :class="{ picked: store.fields.includes(row.field) }">
                  <td class="diff-label">{{ row.label }}</td>
                  <td class="diff-from">{{ row.from || "—" }}</td>
                  <td class="diff-to">{{ row.to }}</td>
                </tr>
              </tbody>
            </table>
            <p v-else class="preview-hint">{{ t("match.noDiff") }}</p>

            <div v-if="lyricsPreview" class="lyrics-box">
              <div class="lyrics-head">
                <span>{{ t("match.lyricsPreview") }}</span>
                <span v-if="preview.lyrics?.timed" class="tag tag-lyrics">{{ t("lyrics.timed") }}</span>
              </div>
              <pre class="lyrics-text">{{ lyricsPreview }}</pre>
            </div>
          </template>
        </div>
      </div>

      <footer class="dialog-foot">
        <div class="foot-left">
          <label class="inline">
            <span>{{ t("match.strategy") }}</span>
            <select v-model="store.strategy" class="select">
              <option value="overwrite">{{ t("match.overwrite") }}</option>
              <option value="fillEmpty">{{ t("match.fillEmpty") }}</option>
              <option value="selected">{{ t("match.selected") }}</option>
            </select>
          </label>

          <div v-if="store.strategy === 'selected'" class="field-picker">
            <button class="link" @click="store.selectAllFields()">{{ t("match.selectAll") }}</button>
            <button class="link" @click="store.clearAllFields()">{{ t("match.clearAll") }}</button>
            <label v-for="f in MATCH_FIELDS" :key="f" class="field-chip" :class="{ on: store.fields.includes(f) }">
              <input
                type="checkbox"
                :checked="store.fields.includes(f)"
                @change="store.toggleField(f)"
              />
              <span>{{ t(`field.${f}`) }}</span>
            </label>
          </div>

          <div class="media-actions">
            <button class="link" :disabled="store.mediaLoading" @click="store.searchMedia('cover')">
              {{ t("match.onlyCover") }}
            </button>
            <button class="link" :disabled="store.mediaLoading" @click="store.searchMedia('lyrics')">
              {{ t("match.onlyLyrics") }}
            </button>
          </div>
        </div>

        <div class="foot-actions">
          <button class="button" @click="close">{{ t("match.close") }}</button>
          <button
            class="button button-primary"
            :disabled="!previewFor || store.applying"
            @click="store.apply()"
          >
            {{ t("match.apply") }}
          </button>
        </div>
      </footer>

      <div v-if="store.mediaItems.length" class="media-strip">
        <div class="media-head">
          <span>{{ store.mediaKind === "cover" ? t("match.coverCandidates") : t("match.lyricsCandidates") }}</span>
          <button class="link" @click="store.mediaItems = []">{{ t("match.close") }}</button>
        </div>
        <div class="media-body">
          <button
            v-for="item in store.mediaItems"
            :key="item.candidateId"
            class="media-item"
            @click="store.applyMedia(item.candidateId)"
          >
            <img v-if="item.base64" :src="`data:${item.mime || 'image/jpeg'};base64,${item.base64}`" alt="" />
            <pre v-else class="media-lyrics">{{ item.preview }}</pre>
            <span class="media-meta">{{ item.providerName }} · {{ percent(item.score) }}</span>
          </button>
        </div>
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
  width: min(980px, 100%);
  max-height: 90vh;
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

.head-text {
  min-width: 0;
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
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 560px;
}

.head-actions {
  display: flex;
  align-items: center;
  gap: 8px;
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
  display: grid;
  grid-template-columns: minmax(280px, 1fr) minmax(0, 1.1fr);
}

.candidates {
  list-style: none;
  margin: 0;
  padding: 8px;
  overflow: auto;
  border-right: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.empty-row {
  padding: 24px 12px;
  text-align: center;
  color: var(--text-3);
  font-size: 13px;
}

.candidate {
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  cursor: pointer;
}

.candidate:hover {
  border-color: var(--border-strong);
}

.candidate.on {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}

.cand-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.cand-title {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.score {
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 11px;
  padding: 0 5px;
  border-radius: 999px;
  border: 1px solid var(--border);
  color: var(--text-2);
}

.score.high {
  color: var(--ok);
  border-color: var(--ok);
}

.score.mid {
  color: var(--warn);
  border-color: var(--warn);
}

.cand-meta {
  margin-top: 2px;
  font-size: 12px;
  color: var(--text-2);
  display: flex;
  gap: 4px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.cand-tags {
  margin-top: 6px;
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}

.tag {
  font-size: 10px;
  padding: 0 6px;
  border-radius: 999px;
  background: var(--surface-2);
  color: var(--text-2);
  border: 1px solid var(--border);
}

.tag-cover {
  color: var(--accent);
  border-color: var(--accent);
}

.tag-lyrics {
  color: var(--ok);
  border-color: var(--ok);
}

.preview {
  padding: 12px 14px;
  overflow: auto;
  min-width: 0;
}

.preview-hint {
  color: var(--text-3);
  font-size: 13px;
  margin: 8px 0;
}

.cover-box {
  display: flex;
  align-items: flex-end;
  gap: 8px;
  margin-bottom: 10px;
}

.cover-box img {
  max-width: 128px;
  max-height: 128px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
}

.cover-size {
  font-size: 11px;
  color: var(--text-3);
}

.diff {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
  margin-bottom: 10px;
}

.diff th {
  text-align: left;
  font-weight: 500;
  color: var(--text-3);
  padding: 3px 6px;
  border-bottom: 1px solid var(--border);
}

.diff td {
  padding: 3px 6px;
  border-bottom: 1px solid var(--border);
  vertical-align: top;
  word-break: break-all;
}

.diff-label {
  color: var(--text-2);
  white-space: nowrap;
}

.diff-from {
  color: var(--text-3);
}

.diff-to {
  color: var(--text);
}

.diff tr.picked .diff-to {
  color: var(--accent);
  font-weight: 600;
}

.lyrics-box {
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  overflow: hidden;
}

.lyrics-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 5px 9px;
  background: var(--surface-2);
  font-size: 11px;
  color: var(--text-2);
}

.lyrics-text {
  margin: 0;
  padding: 8px 10px;
  font-size: 12px;
  line-height: 1.5;
  max-height: 150px;
  overflow: auto;
  white-space: pre-wrap;
  color: var(--text-2);
}

.dialog-foot {
  border-top: 1px solid var(--border);
  padding: 10px 14px;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.foot-left {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.inline {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-2);
}

.select {
  padding: 4px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
}

.field-picker {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  align-items: center;
  max-width: 620px;
}

.field-chip {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 999px;
  border: 1px solid var(--border);
  color: var(--text-3);
  cursor: pointer;
}

.field-chip.on {
  color: var(--accent);
  border-color: var(--accent);
  background: var(--accent-soft);
}

.field-chip input {
  display: none;
}

.media-actions {
  display: flex;
  gap: 10px;
}

.link {
  border: none;
  background: none;
  color: var(--accent);
  font-size: 12px;
  cursor: pointer;
  padding: 0;
}

.link:disabled {
  color: var(--text-3);
  cursor: default;
}

.foot-actions {
  display: flex;
  gap: 8px;
  align-items: center;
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

.banner {
  margin: 8px 14px 0;
  padding: 6px 10px;
  border-radius: var(--radius-sm);
  font-size: 12px;
  cursor: pointer;
}

.banner-error {
  background: var(--danger-soft, rgba(220, 60, 60, 0.12));
  color: var(--danger, #c0392b);
}

.media-strip {
  border-top: 1px solid var(--border);
  background: var(--surface-2);
}

.media-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 14px;
  font-size: 12px;
  color: var(--text-2);
}

.media-body {
  display: flex;
  gap: 8px;
  overflow-x: auto;
  padding: 0 14px 12px;
}

.media-item {
  flex: none;
  width: 96px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  padding: 4px;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.media-item:hover {
  border-color: var(--accent);
}

.media-item img {
  width: 100%;
  height: 86px;
  object-fit: cover;
  border-radius: 4px;
}

.media-lyrics {
  margin: 0;
  height: 86px;
  overflow: hidden;
  font-size: 9px;
  line-height: 1.4;
  color: var(--text-2);
  white-space: pre-wrap;
}

.media-meta {
  font-size: 10px;
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
