<script setup>
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { MATCH_FIELDS, useMatchStore } from "@/stores/match";

const props = defineProps({
  open: { type: Boolean, default: false },
  trackId: { type: String, default: "" },
  // 从工具栏"图片源/歌词源/组合标签源"进来时直接落在对应模式，
  // 不再让用户打开面板后再切一次。
  mode: { type: String, default: "all" },
});
const emit = defineEmits(["close"]);

const { t } = useI18n();
const store = useMatchStore();

const track = computed(() => store.activeTrack);
const preview = computed(() => store.preview);
const previewFor = computed(() => preview.value?.candidate?.id || "");

// 四个入口对应四种搜索模式：一次只打一类源。
const MODES = computed(() => [
  { key: "all", label: t("match.modeAll") },
  { key: "tags", label: t("match.modeTags") },
  { key: "cover", label: t("match.modeCover") },
  { key: "lyrics", label: t("match.modeLyrics") },
]);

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

// 歌词模式：左侧只做浏览，右侧看全文再决定加不加入。
// 默认选中第一条，搜完右侧就有内容，不必先点一下才知道能看什么。
const pickedLyricsId = ref("");
const pickedLyrics = computed(
  () => store.mediaItems.find((item) => item.candidateId === pickedLyricsId.value) || null
);

watch(
  () => store.mediaItems,
  (items) => {
    // 重新搜索会换一批 id，旧选中项失效时回落到第一条。
    if (!items.some((item) => item.candidateId === pickedLyricsId.value)) {
      pickedLyricsId.value = items[0]?.candidateId || "";
    }
  }
);

// 整篇交给预览列滚动。原来只取前 12 行，后半段歌词用户根本看不到，
// 判断这条候选对不对就只能靠前几句，等于盲选。
const lyricsPreview = computed(() => preview.value?.lyrics?.text || "");

watch(
  () => [props.open, props.trackId, props.mode],
  async ([open, trackId, mode]) => {
    if (!open || !trackId) return;
    if (store.providers.length === 0) await store.loadProviders();
    // 一点即搜：有缓存就先显示缓存，没有缓存直接联网。
    await store.openDialog(trackId, { mode: mode || "all", autoSearch: true });
  },
  { immediate: true }
);

async function close() {
  store.closeDialog();
  emit("close");
}

function switchMode(mode) {
  if (store.mode === mode) return;
  store.search(mode);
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
          <div class="mode-tabs">
            <button
              v-for="m in MODES"
              :key="m.key"
              type="button"
              class="mode"
              :class="{ on: store.mode === m.key }"
              @click="switchMode(m.key)"
            >
              {{ m.label }}
            </button>
          </div>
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
        <!-- 图片模式：只出图，点图即加入封面 -->
        <template v-if="store.mode === 'cover'">
          <p v-if="store.searching" class="empty-row">{{ t("match.searching") }}</p>
          <p v-else-if="!store.mediaItems.length" class="empty-row">{{ t("match.noCandidate") }}</p>
          <div v-else class="cover-grid">
            <button
              v-for="item in store.mediaItems"
              :key="item.candidateId"
              type="button"
              class="cover-cell"
              :title="`${item.providerName} · ${percent(item.score)}`"
              @click="store.applyMedia(item.candidateId)"
            >
              <img :src="`data:${item.mime || 'image/jpeg'};base64,${item.base64}`" alt="" />
            </button>
          </div>
        </template>

        <!-- 歌词模式：左列表浏览，右侧看全文再决定是否加入 -->
        <template v-else-if="store.mode === 'lyrics'">
          <p v-if="store.searching" class="empty-row full-row">{{ t("match.searching") }}</p>
          <p v-else-if="!store.mediaItems.length" class="empty-row full-row">
            {{ t("match.noCandidate") }}
          </p>
          <template v-else>
            <ul class="candidates">
              <li v-for="item in store.mediaItems" :key="item.candidateId">
                <button
                  type="button"
                  class="candidate lyrics-item"
                  :class="{ on: pickedLyricsId === item.candidateId }"
                  @click="pickedLyricsId = item.candidateId"
                >
                  <div class="cand-head">
                    <span class="cand-title">{{ item.title || item.providerName }}</span>
                    <span class="score" :class="scoreClass(item.score)">{{ percent(item.score) }}</span>
                  </div>
                  <div class="cand-meta">
                    <span>{{ item.providerName }}</span>
                    <span v-if="item.timed" class="tag tag-lyrics">{{ t("lyrics.timed") }}</span>
                  </div>
                  <pre class="lyrics-text small">{{ item.preview }}</pre>
                </button>
              </li>
            </ul>

            <div class="lyrics-detail">
              <div class="lyrics-head">
                <span class="lyrics-name">
                  {{ pickedLyrics?.title || pickedLyrics?.providerName }}
                </span>
                <span v-if="pickedLyrics?.timed" class="tag tag-lyrics">{{ t("lyrics.timed") }}</span>
                <button
                  type="button"
                  class="button button-primary add-lyrics"
                  :disabled="store.applying"
                  @click="store.applyMedia(pickedLyricsId)"
                >
                  {{ t("match.addLyrics") }}
                </button>
              </div>
              <pre class="lyrics-text full">{{ pickedLyrics?.text || pickedLyrics?.preview }}</pre>
            </div>
          </template>
        </template>

        <!-- 标签模式：候选列表 + 逐字段/封面/歌词加入 -->
        <template v-else>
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
              <button
                type="button"
                class="add-btn cover-add"
                :disabled="store.applying"
                :title="t('match.addCover')"
                @click="store.applyCover()"
              >
                ＋ {{ t("match.addCover") }}
              </button>
            </div>

            <table v-if="diffs.length" class="diff">
              <thead>
                <tr>
                  <th>{{ t("match.field") }}</th>
                  <th>{{ t("match.current") }}</th>
                  <th>{{ t("match.incoming") }}</th>
                  <th class="add-col"></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in diffs" :key="row.field">
                  <td class="diff-label">{{ row.label }}</td>
                  <td class="diff-from">{{ row.from || "—" }}</td>
                  <td class="diff-to">{{ row.to }}</td>
                  <td class="add-col">
                    <button
                      type="button"
                      class="add-btn"
                      :disabled="store.applying"
                      :title="t('match.addField')"
                      @click="store.applyField(row.field)"
                    >
                      ＋
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
            <p v-else class="preview-hint">{{ t("match.noDiff") }}</p>

            <div v-if="lyricsPreview" class="lyrics-box">
              <div class="lyrics-head">
                <span>{{ t("match.lyricsPreview") }}</span>
                <span v-if="preview.lyrics?.timed" class="tag tag-lyrics">{{ t("lyrics.timed") }}</span>
                <button
                  type="button"
                  class="add-btn"
                  :disabled="store.applying"
                  :title="t('match.addLyrics')"
                  @click="store.applyLyrics()"
                >
                  ＋ {{ t("match.addLyrics") }}
                </button>
              </div>
              <pre class="lyrics-text">{{ lyricsPreview }}</pre>
            </div>
          </template>
        </div>
        </template>
      </div>

      <footer class="dialog-foot">
        <div class="foot-left">
          <span class="foot-hint">{{ t("match.strategyHint") }}</span>
        </div>

        <div class="foot-actions">
          <button class="button" @click="close">{{ t("match.close") }}</button>
          <button
            class="button"
            :disabled="!store.activeTrack?.dirty || store.applying || store.saving"
            @click="store.saveNow()"
          >
            {{ store.saving ? t("match.saving") : t("match.applyAndSave") }}
          </button>
          <button
            class="button button-primary"
            :disabled="!previewFor || store.applying"
            @click="store.apply()"
          >
            {{ t("match.apply") }}
          </button>
        </div>
      </footer>
    </section>
  </div>
</template>

<style scoped>
/* ---------- 模式切换 ---------- */
.mode-tabs {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 2px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--bg-2, rgba(0, 0, 0, 0.03));
}

.mode {
  padding: 4px 10px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--text-2);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}

.mode:hover {
  color: var(--text);
}

.mode.on {
  background: var(--surface);
  color: var(--accent);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
}

/* ---------- 图片网格 ---------- */
/* body 是两列网格，图片网格要跨满整行；歌词模式则是标准两栏。 */
.cover-grid {
  grid-column: 1 / -1;
  min-height: 0;
  overflow: auto;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(132px, 1fr));
  gap: 10px;
  padding: 4px;
  align-content: start;
}

.cover-cell {
  padding: 0;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  overflow: hidden;
  background: var(--bg-2, rgba(0, 0, 0, 0.03));
  aspect-ratio: 1;
  cursor: pointer;
}

.cover-cell img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.cover-cell:hover {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}

/* ---------- 歌词：左列表 + 右全文 ---------- */
/* 空态在两栏网格里要跨满，否则只占左列一半。 */
.empty-row.full-row {
  grid-column: 1 / -1;
}

/* 列表项本身是 button，样式沿用 .candidate，这里只补回被 button 默认样式改掉的部分。 */
.lyrics-item {
  display: block;
  width: 100%;
  text-align: left;
  font: inherit;
  color: var(--text);
}

/* 左侧只留两三行做识别，全文去右侧看。
   带 .small 是为了压过下面 .lyrics-text.small 的 76px。 */
.lyrics-item .lyrics-text.small {
  max-height: 52px;
  margin-top: 6px;
}

.lyrics-detail {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}

.lyrics-detail .lyrics-head {
  flex: none;
  gap: 8px;
  padding: 8px 12px;
}

.lyrics-name {
  font-size: 12px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.add-lyrics {
  margin-left: auto;
  padding: 3px 10px;
  font-size: 12px;
}

/* 真正的长窗口：吃掉右列剩余高度，全文在这里滚动。 */
.lyrics-text.full {
  flex: 1;
  min-height: 0;
  max-height: none;
  overflow: auto;
  padding: 10px 12px;
  line-height: 1.7;
}

.lyrics-text.small {
  max-height: 76px;
  font-size: 11px;
}

/* ---------- 逐个加入 ---------- */
.add-btn {
  padding: 2px 6px;
  border: 1px solid var(--border-strong, var(--border));
  border-radius: 4px;
  background: var(--surface);
  color: var(--accent);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}

.add-btn:hover:not(:disabled) {
  border-color: var(--accent);
  background: var(--accent-soft);
}

.add-btn:disabled {
  opacity: 0.45;
  cursor: default;
}

.cover-box {
  position: relative;
}

.cover-add {
  position: absolute;
  right: 6px;
  bottom: 6px;
}

.add-col {
  width: 44px;
  text-align: center;
}

.foot-hint {
  font-size: 12px;
  color: var(--text-3);
}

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
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: 12px 14px;
  overflow: auto;
  min-width: 0;
}

/* 封面、diff 表、提示都按自身内容高度走，不参与剩余空间分配。
   只有歌词块吃剩下的高度，否则它永远只能按内容撑开那 150px。 */
.preview > :not(.lyrics-box) {
  flex: none;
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
  display: flex;
  flex-direction: column;
  /* 吃掉预览列剩下的高度。basis 用 0 而不是 auto：auto 会先按歌词全文
     撑开、把预览列顶出滚动条，0 才是"从剩余空间里分配"。
     180px 是下限，保证 diff 表很长时仍有一屏可读，再往下整体滚动。 */
  flex: 1 1 0;
  min-height: 180px;
}

.lyrics-box .lyrics-head {
  flex: none;
}

.lyrics-box .lyrics-text {
  flex: 1;
  min-height: 0;
  /* 覆盖下面的 150px：这个块的高度由父级决定，不再写死。 */
  max-height: none;
  overflow: auto;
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
