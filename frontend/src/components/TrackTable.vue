<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { useColumnsStore } from "@/stores/columns";
import { cellValue } from "@/utils/columns";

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

const emit = defineEmits([
  "activate",
  "toggle-select",
  "sort",
  "load-more",
  "select-all",
  "open-columns",
]);
const { t } = useI18n();
const columns = useColumnsStore();

// 行高固定是虚拟滚动的前提：只有固定高度才能用 index * ROW 定位，
// 也才能用容器高度反推可视区行数。
const ROW = 36;
const BUFFER = 10;

const scroller = ref(null);
const headViewport = ref(null);
const scrollTop = ref(0);
const viewport = ref(600);
let observer = null;

function onScroll() {
  const el = scroller.value;
  if (!el) return;
  scrollTop.value = el.scrollTop;
  // 表头与行共用 grid template，只要横向偏移一致就永远对齐。
  if (headViewport.value) headViewport.value.scrollLeft = el.scrollLeft;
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
  stopResize();
});

function sortIndicator(field) {
  if (props.sortBy !== field) return "";
  return props.desc ? "↓" : "↑";
}

function cellText(key, item) {
  return cellValue(key, item, t);
}

function isEmptyCell(key, item) {
  const v = cellText(key, item);
  return v === "—" || v === "";
}

// ---------- 列宽拖拽 ----------
let drag = null;

function startResize(key, event) {
  event.preventDefault();
  event.stopPropagation();
  drag = { key, startX: event.clientX, startW: columns.width(key), moved: false };
  document.addEventListener("mousemove", onResize);
  document.addEventListener("mouseup", stopResize);
}

function onResize(event) {
  if (!drag) return;
  const delta = event.clientX - drag.startX;
  if (Math.abs(delta) < 2 && !drag.moved) return;
  columns.setWidthLocal(drag.key, drag.startW + delta);
  drag.moved = true;
}

async function stopResize() {
  document.removeEventListener("mousemove", onResize);
  document.removeEventListener("mouseup", stopResize);
  if (drag?.moved) await columns.persistWidths();
  drag = null;
}
</script>

<template>
  <div class="table">
    <div ref="headViewport" class="head-viewport">
      <div
        class="head"
        :style="{ gridTemplateColumns: columns.template, width: `${columns.totalWidth}px` }"
      >
        <div class="cell cell-check">
          <input
            type="checkbox"
            :checked="allVisibleSelected"
            :aria-label="t('lib.selected', { n: selected.size })"
            @change="emit('select-all')"
          />
        </div>
        <div
          v-for="col in columns.shown"
          :key="col.key"
          class="cell cell-head"
          :class="`align-${col.align}`"
        >
          <button class="head-button" @click="emit('sort', col.key)">
            <span>{{ t(col.label) }}</span><span class="arrow">{{ sortIndicator(col.key) }}</span>
          </button>
          <span
            class="resizer"
            :title="t('lib.resizeColumn')"
            @mousedown="startResize(col.key, $event)"
          ></span>
        </div>
      </div>
    </div>

    <div ref="scroller" class="body" @scroll.passive="onScroll">
      <div
        class="spacer"
        :style="{ height: `${items.length * ROW}px`, width: `${columns.totalWidth}px` }"
      >
        <div
          v-for="row in windowRows"
          :key="row.item.id"
          class="row"
          :class="{
            active: row.item.id === activeId,
            dirty: row.item.dirty,
            failed: row.item.status === 'failed',
          }"
          :style="{
            transform: `translateY(${row.index * ROW}px)`,
            gridTemplateColumns: columns.template,
            width: `${columns.totalWidth}px`,
          }"
          @click="emit('activate', row.item.id)"
        >
          <div class="cell cell-check" @click.stop>
            <input
              type="checkbox"
              :checked="selected.has(row.item.id)"
              @change="emit('toggle-select', row.item.id)"
            />
          </div>
          <div
            v-for="col in columns.shown"
            :key="col.key"
            class="cell"
            :class="[`align-${col.align}`, { mono: col.key !== 'fileName' && col.key !== 'comment' }]"
            :title="cellText(col.key, row.item)"
          >
            <span class="ellipsis" :class="{ muted: isEmptyCell(col.key, row.item) }">
              {{ cellText(col.key, row.item) }}
            </span>
          </div>
        </div>
      </div>

      <div v-if="loadingMore" class="loading-more">{{ t("lib.loadMore") }}…</div>
      <button class="columns-button" :title="t('lib.columns')" @click="emit('open-columns')">
        ⚙ {{ t("lib.columns") }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.table {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100%;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  overflow: hidden;
  position: relative;
}

.head-viewport {
  overflow: hidden;
  flex: none;
  border-bottom: 1px solid var(--border);
  background: var(--surface-2);
}

.head {
  display: grid;
  align-items: center;
  height: 34px;
}

.cell {
  padding: 0 8px;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  overflow: hidden;
}

.cell-head {
  position: relative;
  padding: 0;
  overflow: visible;
}

.head-button {
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0 8px;
  border: 0;
  background: transparent;
  color: var(--text-2);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  text-align: left;
}

.head-button:hover {
  color: var(--accent);
}

.align-right .head-button {
  justify-content: flex-end;
}

.align-center .head-button {
  justify-content: center;
}

.resizer {
  position: absolute;
  right: -3px;
  top: 0;
  bottom: 0;
  width: 7px;
  cursor: col-resize;
  z-index: 2;
}

.resizer::after {
  content: "";
  position: absolute;
  left: 3px;
  top: 6px;
  bottom: 6px;
  width: 1px;
  background: var(--border);
}

.resizer:hover::after {
  background: var(--accent);
  width: 2px;
}

.cell-check {
  justify-content: center;
  padding: 0;
}

.align-right {
  justify-content: flex-end;
}

.align-center {
  justify-content: center;
}

.arrow {
  font-size: 10px;
  color: var(--accent);
}

.body {
  position: relative;
  flex: 1;
  overflow: auto; /* 横向滚动条在表格底部，列多时可以直接拉 */
  min-height: 0;
}

.spacer {
  position: relative;
}

.row {
  position: absolute;
  top: 0;
  left: 0;
  height: 36px;
  display: grid;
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

.ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 100%;
}

.muted {
  color: var(--text-3);
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
  font-size: 12px;
  color: var(--text-2);
}

.dot-unread {
  background: var(--warn);
}

.loading-more {
  padding: 8px;
  text-align: center;
  font-size: 12px;
  color: var(--text-3);
}

/* 列设置按钮浮在表格右下角，不占一行高度。 */
.columns-button {
  position: sticky;
  left: calc(100% - 92px);
  bottom: 6px;
  z-index: 3;
  padding: 4px 8px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text-2);
  font-size: 11px;
  cursor: pointer;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
}

.columns-button:hover {
  color: var(--accent);
  border-color: var(--accent);
}
</style>
