<script setup>
// 带下拉的主段按钮：主段是一个动作，右侧箭头展开一组动作。
//
// 点箭头展开、点遮罩关闭。不用 hover：鼠标扫过工具栏时会一路弹开菜单，
// 反而妨碍点别的按钮。
import { ref } from "vue";

import { ICONS } from "@/utils/icons";

const props = defineProps({
  icon: { type: String, default: "" },
  label: { type: String, required: true },
  // 悬停提示。不传就用 label。
  title: { type: String, default: "" },
  disabled: { type: Boolean, default: false },
  // 主段是否用强调色（对应原来那个蓝底的"添加目录"）。
  primary: { type: Boolean, default: false },
  // 该组没有独立主操作时设成 true：点主段也展开菜单，
  // 否则会出现"点了没反应"的死按钮。
  openOnPrimary: { type: Boolean, default: false },
  // [{ key, label, disabled }]，菜单项只出文字。
  items: { type: Array, default: () => [] },
});

const emit = defineEmits(["primary", "select"]);

const open = ref(false);

function onPrimary() {
  if (props.disabled) return;
  if (props.openOnPrimary) {
    open.value = !open.value;
    return;
  }
  open.value = false;
  emit("primary");
}

function toggle() {
  if (props.disabled) return;
  open.value = !open.value;
}

function pick(item) {
  if (item.disabled) return;
  open.value = false;
  emit("select", item.key);
}
</script>

<template>
  <div class="split">
    <button
      type="button"
      class="main"
      :class="{ primary }"
      :disabled="disabled"
      :title="title || label"
      @click="onPrimary"
    >
      <svg
        v-if="icon"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.7"
        stroke-linecap="round"
        stroke-linejoin="round"
      >
        <path v-for="(d, i) in ICONS[icon] || []" :key="i" :d="d" />
      </svg>
      <span class="label">{{ label }}</span>
    </button>
    <button type="button" class="toggle" :disabled="disabled" :title="label" @click="toggle">
      <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round">
        <path d="M3 4.5 6 7.5l3-3" />
      </svg>
    </button>

    <!-- 罩层铺满窗口：点外面即关闭，不用给每个元素挂 handler。 -->
    <div v-if="open" class="mask" @click="open = false"></div>
    <div v-if="open" class="menu">
      <button
        v-for="item in items"
        :key="item.key"
        type="button"
        class="item"
        :disabled="item.disabled"
        @click="pick(item)"
      >
        {{ item.label }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.split {
  position: relative;
  display: inline-flex;
  flex: none;
  height: 30px;
}

.main {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: 30px;
  padding: 0 6px;
  border: 1px solid var(--border-strong);
  border-right: 0;
  border-radius: var(--radius-sm) 0 0 var(--radius-sm);
  background: var(--surface);
  color: var(--text-2);
  font-family: inherit;
  font-size: 11px;
  line-height: 1;
  cursor: pointer;
}

.main svg {
  width: 11px;
  height: 11px;
}

.main.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}

.main.primary:hover:not(:disabled) {
  background: var(--accent-hover);
  border-color: var(--accent-hover);
  color: #fff;
}

.toggle {
  display: grid;
  place-items: center;
  width: 18px;
  height: 30px;
  padding: 0;
  border: 1px solid var(--border-strong);
  border-radius: 0 var(--radius-sm) var(--radius-sm) 0;
  background: var(--surface);
  color: var(--text-3);
  cursor: pointer;
}

.toggle svg {
  width: 10px;
  height: 10px;
}

.main:hover:not(:disabled),
.toggle:hover:not(:disabled) {
  border-color: var(--accent);
  color: var(--accent);
}

.main.primary:hover:not(:disabled) {
  color: #fff;
}

.main:disabled,
.toggle:disabled {
  opacity: 0.4;
  cursor: default;
}

.label {
  white-space: nowrap;
}

.mask {
  position: fixed;
  inset: 0;
  z-index: 44;
}

.menu {
  position: absolute;
  top: 100%;
  left: 0;
  z-index: 45;
  min-width: 148px;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  box-shadow: 0 10px 24px rgba(16, 20, 28, 0.16);
}

.item {
  display: block;
  width: 100%;
  padding: 6px 10px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text);
  font-family: inherit;
  font-size: 12px;
  text-align: left;
  white-space: nowrap;
  cursor: pointer;
}

.item:hover:not(:disabled) {
  background: var(--surface-2);
}

.item:disabled {
  color: var(--text-3);
  cursor: default;
}
</style>
