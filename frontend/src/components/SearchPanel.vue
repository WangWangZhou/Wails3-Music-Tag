<script setup>
// 曲库搜索：常驻输入框改成图标 + 浮层。
//
// 为什么不做成展开输入框：工具栏本来就挤，常驻 240px 的输入框
// 在窄窗口会把右侧控件推到第二行；而且搜索是"用一下就走"的动作，
// 摆在浮层里更符合频率。打开即聚焦，键盘用户不用再点一次输入框。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import IconButton from "@/components/IconButton.vue";

const props = defineProps({
  modelValue: { type: String, default: "" },
  open: { type: Boolean, default: false },
  total: { type: Number, default: 0 },
});
const emit = defineEmits(["update:modelValue", "update:open", "flush"]);

const { t } = useI18n();

const trigger = ref(null);
const panel = ref(null);
const inputEl = ref(null);
const pos = ref({ top: 0, right: 0 });

// 有关键词时按钮常亮：面板关掉后也要能一眼看出列表正被过滤。
const filtering = computed(() => props.modelValue.trim() !== "");

function place() {
  const el = trigger.value?.$el ?? trigger.value;
  const rect = el?.getBoundingClientRect?.();
  if (!rect) return;
  pos.value = {
    top: rect.bottom + 6,
    right: Math.max(8, window.innerWidth - rect.right),
  };
}

async function openPanel() {
  place();
  emit("update:open", true);
  await nextTick();
  inputEl.value?.focus();
  inputEl.value?.select?.();
}

function close() {
  emit("update:open", false);
  // 焦点还给按钮，键盘用户不会掉回文档开头。
  (trigger.value?.$el ?? trigger.value)?.focus?.();
}

function toggle() {
  if (props.open) close();
  else openPanel();
}

function onInput(event) {
  emit("update:modelValue", event.target.value);
}

function clear() {
  emit("update:modelValue", "");
  // 清除要立即生效，不能等防抖：留着旧结果会让人以为没清掉。
  emit("flush", "");
  inputEl.value?.focus();
}

function onPanelKeydown(event) {
  if (event.key === "Escape") {
    event.preventDefault();
    close();
  } else if (event.key === "Enter") {
    event.preventDefault();
    emit("flush", props.modelValue);
  }
}

function onDocPointerDown(event) {
  if (!props.open) return;
  const el = trigger.value?.$el ?? trigger.value;
  if (panel.value?.contains(event.target) || el?.contains?.(event.target)) return;
  emit("update:open", false);
}

// 面板靠触发按钮的视口坐标定位，窗口尺寸一变就失效，重新算一次。
function onResize() {
  if (props.open) place();
}

// 外部把 open 置真时（比如以后的快捷键唤起）也要聚焦。
watch(
  () => props.open,
  async (open) => {
    if (!open) return;
    await nextTick();
    inputEl.value?.focus();
  }
);

onMounted(() => {
  document.addEventListener("mousedown", onDocPointerDown);
  window.addEventListener("resize", onResize);
});

onBeforeUnmount(() => {
  document.removeEventListener("mousedown", onDocPointerDown);
  window.removeEventListener("resize", onResize);
});
</script>

<template>
  <div class="search-wrap">
    <IconButton
      ref="trigger"
      name="search"
      mode="icon"
      :title="t('lib.search')"
      :on="open || filtering"
      @click="toggle"
    />
    <Teleport to="body">
      <div
        v-if="open"
        ref="panel"
        class="panel"
        :style="{ top: `${pos.top}px`, right: `${pos.right}px` }"
        @keydown="onPanelKeydown"
      >
        <div class="row">
          <input
            ref="inputEl"
            class="input"
            type="search"
            :value="modelValue"
            :placeholder="t('lib.search')"
            spellcheck="false"
            @input="onInput"
          />
          <button
            v-if="modelValue"
            type="button"
            class="clear"
            :title="t('lib.searchClear')"
            @click="clear"
          >
            ×
          </button>
        </div>
        <p class="hint">{{ t("lib.searchPanelHint", { n: total }) }}</p>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.search-wrap {
  display: inline-flex;
}

.panel {
  position: fixed;
  z-index: 90;
  width: 320px;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  box-shadow: 0 10px 30px rgba(16, 20, 28, 0.18);
}

.row {
  display: flex;
  align-items: center;
  gap: 4px;
}

.input {
  flex: 1;
  min-width: 0;
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
  font-family: inherit;
}

.input:focus {
  outline: none;
  border-color: var(--accent);
}

/* WebKit 的 type=search 自带小叉，和下面的清空按钮重复。 */
.input::-webkit-search-cancel-button {
  display: none;
}

.clear {
  flex: none;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-3);
  font-size: 16px;
  line-height: 1;
  cursor: pointer;
}

.clear:hover {
  background: var(--surface-2);
  color: var(--text);
}

.hint {
  margin: 0 2px 1px;
  font-size: 11px;
  color: var(--text-3);
}
</style>
