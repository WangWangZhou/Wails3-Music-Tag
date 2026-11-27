<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

const props = defineProps({
  items: { type: Array, default: () => [] },
  total: { type: Number, default: 0 },
  selected: { type: Object, default: () => new Set() },
  activeId: { type: String, default: "" },
  sortBy: { type: String, default: "fileName" },
  desc: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  loadingMore: { type: Boolean, default: false },
});

const emit = defineEmits(["activate", "toggle-select", "sort", "load-more", "select-all"]);
const { t } = useI18n();

// 行高固定是虚拟滚动的前提：只有固定高度才能用 index * ROW 定位，
// 也才能用容器高度反推可视区行数。
const ROW = 36;
const BUFFER = 10;

const scroller = ref(null);
const scrollTop = ref(0);
const viewport = ref(600);
let observer = null;

function onScroll() {
  const el = scroller.value;
  if (!el) return;
  scrollTop.value = el.scrollTop;
  // 提前 10 行触发加载，滚动条不会出现"到底了才转圈"的停顿感。
  if (scrollTop.value + viewport.value >= props.items.length * ROW - ROW * 10) {
    emit("load-more");
  }
}

const windowRows = computed(() => {
  const start = Math.max(0, Math.floor(scrollTop.value / ROW) - BUFFER);
  const end = Math.min(props.items.length, Math.ceil((scrollTop.value + viewport.value) / ROW) + BUFFER);
  const rows = [];
  for (let i = start; i < end; i += 1) {
    rows.push({ index: i, item: props.items[i] });
  }
  return rows;
});

const allVisibleSelected = computed(
  () => props.items.length > 0 && props.items.every((item) => props.selected.has(item.id))
);

// 结果集变化（排序、过滤、重新导入）时回到顶部；
// 追加下一页时首行不变，不会打断用户的滚动位置。
watch(
  () => props.items[0]?.id ?? "",
  () => {
    if (scroller.value) scroller.value.scrollTop = 0;
    scrollTop.value = 0;
  }
);

onMounted(() => {
  observer = new ResizeObserver((entries) => {
    viewport.value = entries[0].contentRect.height || 600;
  });
  if (scroller.value) observer.observe(scroller.value);
});

onBeforeUnmount(() => {
  if (observer) observer.disconnect();
});

function displayTitle(item) {
  return item.title || item.fileName;
}

function formatDuration(props_) {
  if (!props_?.probed) return "—";
  const total = Math.round(props_.duration);
  if (!total) return "—";
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${m}:${String(s).padStart(2, "0")}`;
}

function formatBitrate(props_) {
  if (!props_?.probed || !props_.bitrate) return "—";
  return `${props_.bitrate} kbps`;
}

function formatSize(bytes) {
  if (!bytes) return "—";
  const mb = bytes / 1024 / 1024;
  return mb >= 1024 ? `${(mb / 1024).toFixed(2)} GB` : `${mb.toFixed(1)} MB`;
}

function statusText(status) {
  if (status === "ready") return t("lib.statusReady");
  if (status === "failed") return t("lib.statusFailed");
  return t("lib.statusUnread");
}

function sortIndicator(field) {
  if (props.sortBy !== field) return "";
  return props.desc ? "↓" : "↑";
}
</script>

<template>
  <div class="table">
    <div class="head">
      <div class="cell cell-check">
        <input
          type="checkbox"
          :checked="allVisibleSelected"
          :aria-label="t('lib.selected', { n: selected.size })"
          @change="emit('select-all')"
        />
      </div>
      <button class="cell cell-head" @click="emit('sort', 'fileName')">
        {{ t("lib.colFile") }}<span class="arrow">{{ sortIndicator("fileName") }}</span>
      </button>
      <button class="cell cell-head" @click="emit('sort', 'title')">
        {{ t("lib.colTitle") }}<span class="arrow">{{ sortIndicator("title") }}</span>
      </button>
      <button class="cell cell-head" @click="emit('sort', 'artist')">
        {{ t("lib.colArtist") }}<span class="arrow">{{ sortIndicator("artist") }}</span>
      </button>
      <button class="cell cell-head cell-num" @click="emit('sort', 'duration')">
        {{ t("lib.colDuration") }}<span class="arrow">{{ sortIndicator("duration") }}</span>
      </button>
      <button class="cell cell-head cell-num" @click="emit('sort', 'bitrate')">
        {{ t("lib.colBitrate") }}<span class="arrow">{{ sortIndicator("bitrate") }}</span>
      </button>
      <div class="cell cell-head cell-status">{{ t("lib.colStatus") }}</div>
    </div>

    <div ref="scroller" class="body" @scroll.passive="onScroll">
      <div class="spacer" :style="{ height: `${items.length * ROW}px` }">
        <div
          v-for="row in windowRows"
          :key="row.item.id"
          class="row"
          :class="{
            active: row.item.id === activeId,
            dirty: row.item.dirty,
            failed: row.item.status === 'failed',
          }"
          :style="{ transform: `translateY(${row.index * ROW}px)` }"
          @click="emit('activate', row.item.id)"
        >
          <div class="cell cell-check" @click.stop>
            <input
              type="checkbox"
              :checked="selected.has(row.item.id)"
              @change="emit('toggle-select', row.item.id)"
            />
          </div>
          <div class="cell cell-file">
            <span class="file-name" :title="row.item.path">{{ displayTitle(row.item) }}</span>
            <span class="file-meta">{{ row.item.format }} · {{ formatSize(row.item.size) }}</span>
          </div>
          <div class="cell cell-title" :title="row.item.title">
            <span v-if="row.item.title" class="ellipsis">{{ row.item.title }}</span>
            <span v-else class="muted">—</span>
          </div>
          <div class="cell ellipsis" :title="row.item.artist">
            <span v-if="row.item.artist">{{ row.item.artist }}</span>
            <span v-else class="muted">—</span>
          </div>
          <div class="cell cell-num mono">{{ formatDuration(row.item.props) }}</div>
          <div class="cell cell-num mono">{{ formatBitrate(row.item.props) }}</div>
          <div class="cell cell-status">
            <span class="dot" :class="`dot-${row.item.status}`"></span>
            <span class="status-text">{{ statusText(row.item.status) }}</span>
          </div>
        </div>
      </div>

      <div v-if="loadingMore" class="loading-more">{{ t("lib.loadMore") }}…</div>
    </div>
  </div>
</template>

<style scoped>
.table {
  --cols: 32px minmax(160px, 1.1fr) minmax(120px, 1fr) minmax(100px, 0.8fr) 68px 84px 78px;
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
  display: grid;
  grid-template-columns: var(--cols);
  align-items: center;
  height: 34px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-2);
  flex: none;
}

.cell {
  padding: 0 8px;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}

.cell-head {
  border: 0;
  background: transparent;
  color: var(--text-2);
  font-weight: 500;
  cursor: pointer;
  height: 100%;
  text-align: left;
  font-size: 12px;
}

.cell-head:hover {
  color: var(--accent);
}

.cell-check {
  justify-content: center;
  padding: 0;
}

.cell-num {
  justify-content: flex-end;
}

.cell-status {
  justify-content: flex-start;
  gap: 5px;
}

.cell-file {
  flex-direction: column;
  align-items: flex-start;
  gap: 0;
  line-height: 1.25;
}

.arrow {
  font-size: 10px;
  color: var(--accent);
}

.body {
  position: relative;
  flex: 1;
  overflow-y: auto;
  overflow-x: hidden;
  min-height: 0;
}

.spacer {
  position: relative;
  width: 100%;
}

.row {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 36px;
  display: grid;
  grid-template-columns: var(--cols);
  align-items: center;
  border-bottom: 1px solid var(--border-subtle, var(--border));
  cursor: default;
  font-size: 13px;
}

.row:hover {
  background: var(--surface-2);
}

.row.active {
  background: var(--accent-soft);
}

/* 脏值用左侧色条提示，比整行变色更克制，也不干扰选中态。 */
.row.dirty::before {
  content: "";
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 2px;
  background: var(--warn);
}

.row.failed {
  opacity: 0.75;
}

.file-name {
  width: 100%;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.file-meta {
  font-size: 11px;
  color: var(--text-3);
  text-transform: uppercase;
  letter-spacing: 0.02em;
}

.cell-title .ellipsis,
.ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.muted {
  color: var(--text-3);
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 12px;
  color: var(--text-2);
}

.dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--text-3);
  flex: none;
}

.dot-ready {
  background: var(--ok);
}

.dot-failed {
  background: var(--danger);
}

.dot-unread {
  background: var(--warn);
}

.status-text {
  font-size: 11px;
  color: var(--text-3);
}

.loading-more {
  padding: 8px;
  text-align: center;
  font-size: 12px;
  color: var(--text-3);
}
</style>
