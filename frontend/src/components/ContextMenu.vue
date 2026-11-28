<script setup>
// 应用内右键菜单。
//
// 用 HTML 而不是系统原生菜单：一是样式能跟界面统一，二是 Android
// 没有右键，长按也可以复用同一个组件。位置在打开时按视口做一次翻转，
// 免得靠边的行弹出菜单后被窗口切掉一半。
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

const props = defineProps({
  open: { type: Boolean, default: false },
  x: { type: Number, default: 0 },
  y: { type: Number, default: 0 },
  items: { type: Array, default: () => [] },
});
const emit = defineEmits(["select", "close"]);

const panel = ref(null);
const pos = ref({ top: "0px", left: "0px" });

async function place() {
  await nextTick();
  const el = panel.value;
  if (!el) return;
  const margin = 8;
  const width = el.offsetWidth;
  const height = el.offsetHeight;
  let left = props.x;
  let top = props.y;
  if (left + width + margin > window.innerWidth) {
    left = Math.max(margin, window.innerWidth - width - margin);
  }
  if (top + height + margin > window.innerHeight) {
    top = Math.max(margin, window.innerHeight - height - margin);
  }
  pos.value = { top: `${top}px`, left: `${left}px` };
}

watch(
  () => props.open,
  (open) => {
    if (open) place();
  }
);

function pick(item) {
  if (!item || item.disabled || item.divider) return;
  emit("select", item.key);
  emit("close");
}

function onPointerDown(event) {
  if (!props.open) return;
  if (panel.value?.contains(event.target)) return;
  emit("close");
}

function onKeydown(event) {
  if (!props.open) return;
  if (event.key === "Escape") emit("close");
}

// 滚动会让菜单脱离它指向的那一行，直接关掉比跟着漂移更合理。
function onScroll() {
  if (props.open) emit("close");
}

onMounted(() => {
  document.addEventListener("mousedown", onPointerDown);
  document.addEventListener("keydown", onKeydown);
  window.addEventListener("resize", onScroll);
  window.addEventListener("scroll", onScroll, true);
});

onBeforeUnmount(() => {
  document.removeEventListener("mousedown", onPointerDown);
  document.removeEventListener("keydown", onKeydown);
  window.removeEventListener("resize", onScroll);
  window.removeEventListener("scroll", onScroll, true);
});
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      ref="panel"
      class="context-menu"
      role="menu"
      :style="pos"
      @contextmenu.prevent
    >
      <template v-for="(item, index) in items" :key="item.key || `divider-${index}`">
        <div v-if="item.divider" class="divider"></div>
        <button
          v-else
          type="button"
          class="entry"
          role="menuitem"
          :class="{ danger: item.danger }"
          :disabled="item.disabled"
          @click="pick(item)"
        >
          {{ item.label }}
        </button>
      </template>
    </div>
  </Teleport>
</template>

<style scoped>
.context-menu {
  position: fixed;
  z-index: 120;
  min-width: 190px;
  padding: 4px;
  display: flex;
  flex-direction: column;
  gap: 1px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  box-shadow: 0 10px 30px rgba(16, 20, 28, 0.2);
}

.entry {
  padding: 7px 10px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text);
  font-family: inherit;
  font-size: 12px;
  text-align: left;
  cursor: pointer;
}

.entry:hover:not(:disabled) {
  background: var(--surface-2);
}

.entry:disabled {
  color: var(--text-3);
  cursor: default;
}

.entry.danger {
  color: var(--danger, #c0392b);
}

.entry.danger:hover:not(:disabled) {
  background: var(--danger-soft, rgba(220, 60, 60, 0.12));
}

.divider {
  height: 1px;
  margin: 4px 2px;
  background: var(--border);
}
</style>
