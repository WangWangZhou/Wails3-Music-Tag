<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { useColumnsStore } from "@/stores/columns";
import { COLUMN_BY_KEY, TAG_KEYS, cellValue } from "@/utils/columns";

const props = defineProps({
  items: { type: Array, default: () => [] },
  total: { type: Number, default: 0 },
  selected: { type: Object, default: () => new Set() },
  activeId: { type: String, default: "" },
  sortBy: { type: String, default: "fileName" },
  desc: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  loadingMore: { type: Boolean, default: false },
  // listKey 变化表示结果集定义变了（换关键词/换排序/重新导入），
  // 只有这时才回到顶部；改名之类的原地刷新要保持滚动位置。
  listKey: { type: Number, default: 0 },
  renameEditing: { type: Boolean, default: false },
  renameDrafts: { type: Object, default: () => ({}) },
  renameErrors: { type: Object, default: () => ({}) },
  renameFocusId: { type: String, default: "" },
  // 有弹层在前台时关掉方向键导航：用户正在匹配面板里翻候选，
  // 底下的列表跟着动会让人分不清焦点在哪。
  shortcuts: { type: Boolean, default: true },
});

const emit = defineEmits([
  "activate",
  "toggle-select",
  "sort",
  "load-more",
  "select-all",
  "rename-input",
  "rename-commit",
  "rename-cancel",
  "row-menu",
  // 表头右键：列设置没有工具栏入口了，这里是主要入口。
  "columns",
]);
const { t } = useI18n();
const columns = useColumnsStore();

// columns.shown / all 存的是列 key（设置里也按 key 持久化），
// 表格模板需要的是列定义；在这里统一转换，避免 t(col.label) 拿到 undefined。
const visibleColumns = computed(() =>
  columns.shown.map((key) => COLUMN_BY_KEY[key]).filter(Boolean)
);

// 行高固定是虚拟滚动的前提：只有固定高度才能用 index * ROW 定位，
// 也才能用容器高度反推可视区行数。
const ROW = 36;
const BUFFER = 10;

const scroller = ref(null);
const headViewport = ref(null);
const scrollTop = ref(0);
const viewport = ref(600);
const tableWidth = ref(0);
let observer = null;

// 表头最小宽度按实际文字宽度测量，而不是拍一个固定值：
// 中文"标签格式"四个字和英文 "Format" 所需宽度差一倍，写死必然有一个不适用。
let measureCtx = null;
const headerWidthCache = new Map();

function headerTextWidth(text) {
  const cached = headerWidthCache.get(text);
  if (cached !== undefined) return cached;
  if (!measureCtx) measureCtx = document.createElement("canvas").getContext("2d");
  // 字体必须与 .head-button 一致，否则量出来的宽度和渲染结果对不上。
  measureCtx.font = '500 12px system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif';
  const width = measureCtx.measureText(text).width;
  headerWidthCache.set(text, width);
  return width;
}

const minWidths = computed(() => {
  const out = {};
  for (const col of visibleColumns.value) {
    // 32 = 排序箭头 12 + 左右内边距 16 + 余量 4。
    // 宁可多留 4px，也不要为了省几个像素把表头挤成两行。
    out[col.key] = Math.ceil(headerTextWidth(t(col.label))) + 32;
  }
  return out;
});

// 表头与数据行必须用同一份 grid 描述，否则横向滚动一列就会错位。
// auto 模式按容器宽度拉伸，fixed 模式保留用户设定的像素宽度；
// minWidths 保证任何模式下表头都能单行显示，放不下时改为横向滚动。
const gridTemplate = computed(() => columns.grid(tableWidth.value, minWidths.value).template);
const gridWidth = computed(() => columns.grid(tableWidth.value, minWidths.value).total);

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
  () => props.listKey,
  () => {
    if (scroller.value) scroller.value.scrollTop = 0;
    scrollTop.value = 0;
  }
);

// ---------- 行内重命名 ----------
// 只聚焦"用户刚点开的那一行"；其余同时打开的行保持静止，
// 否则多选重命名时输入焦点会在最后一行上乱跳。
//
// 用 nextTick + 查询而不是模板 ref：输入框是在 v-for 里按需插入的，
// 渲染期调用 focus 时元素可能还没挂到文档上，焦点会静默丢失。
async function focusRenameInput(id) {
  if (!id) return;
  await nextTick();
  const el = scroller.value?.querySelector(`input[data-rename-id="${id}"]`);
  if (!el) return;
  el.focus();
  el.select();
}

watch(
  () => props.renameFocusId,
  (id) => focusRenameInput(id)
);

watch(
  () => props.renameEditing,
  (on) => {
    if (on) focusRenameInput(props.renameFocusId);
  }
);

function isEditing(id) {
  return props.renameEditing && id in props.renameDrafts;
}

// 扩展名不参与编辑：放在输入框外面只作提示，避免"打错一个字母换了容器格式"。
function extOf(item) {
  const name = item.fileName || item.path || "";
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(dot) : "";
}

function renameErrorText(id) {
  const key = props.renameErrors[id];
  if (!key) return "";
  // 前后端都会给出原因：既有 i18n key，也有后端的中文原因。
  return key.startsWith("renameInline.") ? t(key) : key;
}

function onRowMenu(event, item) {
  emit("row-menu", { id: item.id, x: event.clientX, y: event.clientY });
}

// ---------- 键盘导航 ----------
// 监听挂在 document 上而不是列表容器：行本身不可聚焦（虚拟滚动会
// 反复销毁重建），焦点通常停在 body 或工具栏按钮上，容器收不到按键。
//
// 只移动"选中行"（activeId），绝不碰勾选框——勾选是批量操作的前提，
// 用方向键顺手改掉它会让人在不知情的情况下保存一批文件。
function scrollRowIntoView(index) {
  const el = scroller.value;
  if (!el) return;
  const top = index * ROW;
  const bottom = top + ROW;
  if (top < el.scrollTop) el.scrollTop = top;
  else if (bottom > el.scrollTop + el.clientHeight) el.scrollTop = bottom - el.clientHeight;
}

function onKeydown(event) {
  if (!props.shortcuts || event.defaultPrevented) return;
  if (event.altKey || event.ctrlKey || event.metaKey) return;
  const target = event.target;
  const tag = target?.tagName;
  // 输入态一律让给浏览器：搜索框里的上下键要能移动光标。
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || target?.isContentEditable) return;
  // 行内重命名时上下键属于「在多行之间跳」，不是移光标。
  if (props.renameEditing) return;

  const items = props.items;
  if (items.length === 0) return;
  const current = items.findIndex((item) => item.id === props.activeId);

  let next;
  switch (event.key) {
    case "ArrowDown":
      next = current < 0 ? 0 : current + 1;
      break;
    case "ArrowUp":
      next = current < 0 ? items.length - 1 : current - 1;
      break;
    case "Home":
      next = 0;
      break;
    case "End":
      next = items.length - 1;
      break;
    default:
      return;
  }

  if (next < 0 || next >= items.length) {
    // 到底了还有下一页就先取，让下一次按键能继续往下走。
    if (event.key === "ArrowDown" && items.length < props.total) emit("load-more");
    return;
  }

  event.preventDefault();
  if (next === current) return;
  emit("activate", items[next].id);
  scrollRowIntoView(next);
}

onMounted(() => {
  observer = new ResizeObserver((entries) => {
    const rect = entries[0].contentRect;
    viewport.value = rect.height || 600;
    tableWidth.value = rect.width || 0;
  });
  if (scroller.value) observer.observe(scroller.value);
  document.addEventListener("keydown", onKeydown);
});

onBeforeUnmount(() => {
  if (observer) observer.disconnect();
  document.removeEventListener("keydown", onKeydown);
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
  // 「待读取」同样是占位符，应当和「—」一样淡显，不能看起来像真数据。
  if (item.tagsRead === false && TAG_KEYS.has(key)) return true;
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
  columns.setWidthLocal(drag.key, drag.startW + delta, minWidths.value[drag.key]);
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
  <div class="table" @contextmenu.prevent>
    <div ref="headViewport" class="head-viewport">
      <div
        class="head"
        :style="{ gridTemplateColumns: gridTemplate, width: `${gridWidth}px` }"
        @contextmenu.prevent.stop="emit('columns')"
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
          v-for="col in visibleColumns"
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
        :style="{ height: `${items.length * ROW}px`, width: `${gridWidth}px` }"
      >
        <div
          v-for="row in windowRows"
          :key="row.item.id"
          class="row"
          :class="{
            active: row.item.id === activeId,
            dirty: row.item.dirty,
            failed: row.item.status === 'failed',
            // 编辑行必须抬到相邻行之上：编辑器上下各溢出 4px，
            // 不抬 z-index 就会被后一行盖住一截。
            editing: isEditing(row.item.id),
          }"
          :style="{
            transform: `translateY(${row.index * ROW}px)`,
            gridTemplateColumns: gridTemplate,
            width: `${gridWidth}px`,
          }"
          @click="emit('activate', row.item.id)"
          @contextmenu.prevent.stop="onRowMenu($event, row.item)"
        >
          <div class="cell cell-check" @click.stop>
            <input
              type="checkbox"
              :checked="selected.has(row.item.id)"
              @change="emit('toggle-select', row.item.id)"
            />
          </div>
          <div
            v-for="col in visibleColumns"
            :key="col.key"
            class="cell"
            :class="[
              `align-${col.align}`,
              {
                mono: col.key !== 'fileName' && col.key !== 'comment',
                editing: col.key === 'fileName' && isEditing(row.item.id),
              },
            ]"
            :title="isEditing(row.item.id) ? '' : cellText(col.key, row.item)"
          >
            <template v-if="col.key === 'fileName' && isEditing(row.item.id)">
              <div class="rename-cell" :class="{ bad: renameErrors[row.item.id] }" @click.stop @dblclick.stop>
                <input
                  class="rename-input"
                  :data-rename-id="row.item.id"
                  :value="renameDrafts[row.item.id]"
                  :title="renameErrorText(row.item.id)"
                  spellcheck="false"
                  @input="emit('rename-input', row.item.id, $event.target.value)"
                  @keydown.enter.prevent="emit('rename-commit', row.item.id)"
                  @keydown.esc.prevent="emit('rename-cancel', row.item.id)"
                />
                <span class="rename-ext">{{ extOf(row.item) }}</span>
                <button
                  type="button"
                  class="rename-btn ok"
                  :title="t('renameInline.confirm')"
                  @click.stop="emit('rename-commit', row.item.id)"
                >
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M5 12.5 10 17.5 19 7" />
                  </svg>
                </button>
                <button
                  type="button"
                  class="rename-btn cancel"
                  :title="t('renameInline.cancel')"
                  @click.stop="emit('rename-cancel', row.item.id)"
                >
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
                    <path d="M6 6l12 12M18 6 6 18" />
                  </svg>
                </button>
              </div>
            </template>
            <span v-else class="ellipsis" :class="{ muted: isEmptyCell(col.key, row.item) }">
              {{ cellText(col.key, row.item) }}
            </span>
          </div>
        </div>
      </div>

      <div v-if="loadingMore" class="loading-more">{{ t("lib.loadMore") }}…</div>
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

/* 表头永远单行：宽度已由 minWidths 兜底，这里只是防止极端缩放下折行。 */
.head-button span {
  white-space: nowrap;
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

/* 行内编辑时这一行"长高"：编辑器上下各溢出 4px，
   整表行高与滚动位置都不变，只是这一行看起来高了一截。 */
.row.editing {
  z-index: 5;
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

/* ---------- 行内重命名 ---------- */
/* 编辑器只占"文件名"这一格：行的点击与其它列的可读性都不受影响。 */
.rename-cell {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  gap: 4px;
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
}

/* 编辑时把输入区抬到相邻单元格之上：文件名常常比列宽长，
   挤在原列宽里连自己改的是哪个名字都看不全。
   只横向溢出、不改列宽，避免整张表的列位置跳动。 */
.cell.editing {
  position: relative;
  z-index: 4;
  overflow: visible;
  /* 绝对定位的子元素不再撑高单元格，必须自己撑满行高，
     否则输入框会塌成一条线。 */
  align-self: stretch;
}

.cell.editing .rename-cell {
  position: absolute;
  /* 上下各溢出 4px：编辑时这一行比平常高，字不会被挤扁。 */
  top: -4px;
  bottom: -4px;
  left: 4px;
  width: min(340px, 55vw);
  max-width: none;
  padding: 0 4px;
  border: 1px solid var(--accent);
  border-radius: var(--radius-sm);
  background: var(--surface);
  box-shadow: 0 4px 12px rgba(16, 20, 28, 0.16);
}

/* 边框只留外面这一道：里面的 input 不再画边框，否则两层套在一起。 */
.cell.editing .rename-cell:focus-within {
  box-shadow: 0 0 0 2px var(--accent-soft), 0 4px 12px rgba(16, 20, 28, 0.16);
}

.cell.editing .rename-cell.bad {
  border-color: var(--danger, #c0392b);
  box-shadow: 0 0 0 2px rgba(192, 57, 43, 0.16), 0 4px 12px rgba(16, 20, 28, 0.16);
}

/* width:0 + flex-grow 才能让输入框真正让位给右侧按钮：
   input 的默认固有宽度会把 ✓ / ✕ 挤出单元格。 */
.rename-input {
  flex: 1 1 auto;
  width: 0;
  min-width: 44px;
  height: 22px;
  padding: 0 4px;
  border: 0;
  background: transparent;
  color: var(--text);
  font-family: inherit;
  font-size: 12px;
}

.rename-input:focus {
  outline: none;
}

.rename-ext {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--text-3);
  font-size: 11px;
  white-space: nowrap;
}

.rename-btn {
  flex: none;
  width: 22px;
  height: 22px;
  display: inline-grid;
  place-items: center;
  padding: 0;
  border: 1px solid var(--border);
  border-radius: 4px;
  background: var(--surface);
  color: var(--text-3);
  cursor: pointer;
}

.rename-btn svg {
  width: 12px;
  height: 12px;
}

.rename-btn.ok:hover {
  border-color: var(--ok);
  color: var(--ok);
}

.rename-btn.cancel:hover {
  border-color: var(--danger, #c0392b);
  color: var(--danger, #c0392b);
}

</style>
