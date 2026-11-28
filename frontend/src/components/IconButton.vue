<script setup>
// 工具栏统一用内联 SVG：不引图标库，也不用字体图标，
// 避免 WebView 里字体缺失变成方块。所有按钮都靠 title 说明用途。
import { computed, inject } from "vue";

const props = defineProps({
  name: { type: String, required: true },
  title: { type: String, default: "" },
  // 文字模式下的按钮文案。不传就复用 title —— 多数按钮两者一致，
  // 个别需要短标签时再单独给。
  label: { type: String, default: "" },
  disabled: { type: Boolean, default: false },
  primary: { type: Boolean, default: false },
  on: { type: Boolean, default: false },
  // 显式传入优先；没传就用祖先 provide 的模式，
  // 这样工具栏里十六个按钮不必每个都写一遍 :mode。
  mode: { type: String, default: "" },
});

const emit = defineEmits(["click"]);

const injected = inject("toolbarMode", null);
const mode = computed(() => props.mode || injected?.value || "icon");
const text = computed(() => props.label || props.title);

const ICONS = {
  addFolder: ["M3 6h6l2 2h10v11H3z", "M12 11v5M9.5 13.5h5"],
  addFiles: ["M6 3h8l4 4v14H6z", "M14 3v5h5", "M12 12v6M9 15h6"],
  remove: ["M4 7h16", "M9 7V4h6v3", "M7 7l1 13h8l1-13", "M10 11v6M14 11v6"],
  batch: ["M4 7h10M18 7h2", "M4 17h2M10 17h10", "M14 4v6M6 14v6"],
  rename: ["M4 20h4L19 9l-4-4L4 16z", "M14 6l4 4"],
  // 批量重命名：多行 + 铅笔，与单条重命名的"纯铅笔"区分开。
  batchRename: ["M4 6h10", "M4 12h7", "M4 18h6", "M13 19l6-6a2 2 0 0 0-3-3l-6 6-1 4z"],
  convert: ["M4 8h13l-3-3", "M20 16H7l3 3"],
  // 放大镜：本地曲库搜索。原来挂在「在线匹配」上，那个动作实际是
  // 「全部查找」，改成雷达之后放大镜就归还给搜索框。
  search: ["M10 4a6 6 0 1 0 0 12 6 6 0 0 0 0-12z", "M15 15l5 5"],
  // 全部查找：雷达（中心点 + 两道同心弧），表示"扫全部源、全部字段"，
  // 与搜索的放大镜、匹配策略的魔术棒都不撞。
  match: [
    "M12 12h.01",
    "M9.2 14.8a4 4 0 0 1 0-5.6",
    "M14.8 9.2a4 4 0 0 1 0 5.6",
    "M6.4 17.6a8 8 0 0 1 0-11.2",
    "M17.6 6.4a8 8 0 0 1 0 11.2",
  ],
  // 拖拽抓手：两列三点，按住可以把编辑卡片拖到左侧或右侧。
  grip: ["M8 7h2", "M14 7h2", "M8 12h2", "M14 12h2", "M8 17h2", "M14 17h2"],
  batchMatch: ["M4 5h6v6H4zM14 5h6v6h-6zM4 14h6v5H4zM14 14h6v5h-6z"],
  save: ["M5 4h11l3 3v13H5z", "M9 4v6h6V4", "M8 14h8v6H8z"],
  discard: ["M9 7L4 12l5 5", "M4 12h10a6 6 0 0 1 0 12h-1"],
  clear: ["M13 4l7 7-8 8-7-7z", "M8 14l-4 6", "M10 7l7 7"],
  columns: ["M3 5h18v14H3z", "M9 5v14M15 5v14"],
  // 图片源：一个画框加山与太阳，与"封面"页签的占位图标同形。
  imageSource: ["M3 5h18v14H3z", "M3 16l5-5 4 4 3-3 6 6", "M7.5 9.5a2 2 0 1 1 4 0 2 2 0 0 1-4 0"],
  // 歌词源：八分音符双联，表示"从网络取歌词"。
  lyricSource: ["M9 17V5l10-2v12", "M6 17.5a3 3 0 1 0 6 0 3 3 0 1 0-6 0", "M16 15.5a3 3 0 1 0 6 0 3 3 0 1 0-6 0"],
  // 组合标签源：吊牌加圆孔，指"多个源合并出的标签"。
  tagSource: ["M3 11V4h7l10 10-7 7z", "M7 7.5a1.5 1.5 0 1 1 3 0 1.5 1.5 0 0 1-3 0"],
  // 魔术棒：匹配策略。斜棒加三颗星，与"在线匹配"的放大镜区分。
  magic: ["M4 20L14 10", "M13 4l1.4 2.8L17 8l-2.6 1.2L13 12l-1.4-2.8L9 8l2.6-1.2z", "M19 3v2.5M17.8 4.2h2.5", "M19.5 14v2M18.5 15h2"],
  // 齿轮：菜单入口。用标准八齿轮廓，缩到 17px 时仍然认得出。
  settings: [
    "M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z",
    "M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1.08-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1.08 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.08a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.08a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z",
  ],
};
</script>

<template>
  <button
    class="icon-button"
    :class="[mode, { primary: props.primary, on: props.on }]"
    type="button"
    :title="props.title"
    :aria-label="props.title"
    :disabled="props.disabled"
    @click="emit('click', $event)"
  >
    <!-- 文字模式不出图标：省下来的宽度正是让整排按钮能挤进一行的那部分。 -->
    <svg
      v-if="mode !== 'text'"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      stroke-linejoin="round"
    >
      <path v-for="(d, i) in ICONS[props.name] || []" :key="i" :d="d" />
    </svg>
    <span v-if="mode !== 'icon'" class="label">{{ text }}</span>
  </button>
</template>

<style scoped>
.icon-button {
  width: 30px;
  height: 30px;
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 3px;
  padding: 0;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text-2);
  cursor: pointer;
}

/* 图标 + 文字：宽度交给内容。图标 11px、左右留白 6px、间距 3px 是能压到的极限，
   十六个按钮在主区（窗口宽 - 编辑栏 372px）里尽量挤进一行。 */
.icon-button.iconText {
  width: auto;
  padding: 0 6px;
}

.icon-button.iconText svg {
  width: 11px;
  height: 11px;
}

/* 仅文字：没有图标可用，左右留白给多一点才不像被压扁。 */
.icon-button.text {
  width: auto;
  padding: 0 10px;
}

.label {
  font-family: inherit;
  font-size: 11px;
  line-height: 1;
  white-space: nowrap;
}

.icon-button:hover:not(:disabled) {
  border-color: var(--accent);
  color: var(--accent);
}

.icon-button:disabled {
  opacity: 0.4;
  cursor: default;
}

.icon-button.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}

.icon-button.primary:hover:not(:disabled) {
  background: var(--accent-hover);
  border-color: var(--accent-hover);
  color: #fff;
}

.icon-button.on {
  background: var(--accent-soft);
  border-color: var(--accent);
  color: var(--accent);
}

.icon-button svg {
  width: 17px;
  height: 17px;
}
</style>
