<script setup>
// 工具栏统一用内联 SVG：不引图标库，也不用字体图标，
// 避免 WebView 里字体缺失变成方块。所有按钮都靠 title 说明用途。
import { computed, inject } from "vue";

import { ICONS } from "@/utils/icons";

const props = defineProps({
  name: { type: String, required: true },
  title: { type: String, default: "" },
  // 文字模式下的按钮文案。不传就复用 title —— 多数按钮两者一致，
  // 个别需要短标签时再单独给。
  label: { type: String, default: "" },
  disabled: { type: Boolean, default: false },
  primary: { type: Boolean, default: false },
  on: { type: Boolean, default: false },
  // 显式传入优先；没传就用祖先 provide 的模式。
  mode: { type: String, default: "" },
});

const emit = defineEmits(["click"]);

const injected = inject("toolbarMode", null);
const mode = computed(() => props.mode || injected?.value || "icon");
const text = computed(() => props.label || props.title);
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

/* 图标 + 文字：宽度交给内容。图标 11px、左右留白 6px、间距 3px 是能压到的极限。 */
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
