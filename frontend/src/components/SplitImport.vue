<script setup>
import { ref } from "vue";
import { useI18n } from "vue-i18n";

defineProps({
  disabled: { type: Boolean, default: false },
  // 主按钮文字与提示由调用方给：标签页与歌词页的上下文不同，
  // 但两处的"主段自动导入、下拉选来源"逻辑完全一样。
  label: { type: String, default: "" },
  title: { type: String, default: "" },
});

const emit = defineEmits(["primary", "local", "network"]);
const { t } = useI18n();

const open = ref(false);

function pick(kind) {
  open.value = false;
  emit(kind);
}
</script>

<template>
  <div class="split">
    <button
      type="button"
      class="split-main"
      :disabled="disabled"
      :title="title"
      @click="emit('primary')"
    >
      {{ label }}
    </button>
    <button type="button" class="split-toggle" :disabled="disabled" :title="label" @click="open = !open">
      <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round">
        <path d="M3 4.5 6 7.5l3-3" />
      </svg>
    </button>

    <!-- 罩层铺满窗口：点外面即关闭，不用给每个元素挂 handler。 -->
    <div v-if="open" class="mask" @click="open = false"></div>
    <div v-if="open" class="menu">
      <button type="button" class="menu-item" @click="pick('local')">
        {{ t("lib.lyricImportLocal") }}
      </button>
      <button type="button" class="menu-item" @click="pick('network')">
        {{ t("lib.lyricImportNetwork") }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.split {
  position: relative;
  display: flex;
  flex: none;
}

.split-main {
  /* 垂直 padding 是给歌词页那种 align-items: center 的行用的：
     标签页的 .lyric-row 是 stretch，高度由输入框决定，padding 不影响它。 */
  padding: 5px 10px;
  border: 1px solid var(--border-strong);
  border-right: 0;
  border-radius: var(--radius-sm) 0 0 var(--radius-sm);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  font-family: inherit;
  line-height: 1.45;
  cursor: pointer;
}

.split-toggle {
  display: grid;
  place-items: center;
  width: 24px;
  padding: 5px 0;
  border: 1px solid var(--border-strong);
  border-radius: 0 var(--radius-sm) var(--radius-sm) 0;
  background: var(--surface);
  color: var(--text-3);
  cursor: pointer;
}

.split-toggle svg {
  width: 10px;
  height: 10px;
}

.split-main:hover:not(:disabled),
.split-toggle:hover:not(:disabled) {
  border-color: var(--accent);
  color: var(--accent);
}

.split-main:disabled,
.split-toggle:disabled {
  opacity: 0.5;
  cursor: default;
}

.mask {
  position: fixed;
  inset: 0;
  z-index: 40;
}

.menu {
  position: absolute;
  right: 0;
  top: calc(100% + 4px);
  z-index: 41;
  min-width: 132px;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  box-shadow: 0 10px 24px rgba(16, 20, 28, 0.16);
}

.menu-item {
  display: block;
  width: 100%;
  padding: 6px 10px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text);
  font-size: 12px;
  font-family: inherit;
  text-align: left;
  cursor: pointer;
}

.menu-item:hover {
  background: var(--surface-2);
}
</style>
