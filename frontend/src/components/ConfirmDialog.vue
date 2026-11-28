<script setup>
// 通用确认框。删除文件、清除标签这类不可撤销（或很难撤销）的动作
// 都走这里，保证"确认"这两个字始终出现在同一个位置。
import { onBeforeUnmount, onMounted } from "vue";

const props = defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: "" },
  body: { type: String, default: "" },
  detail: { type: String, default: "" },
  confirmText: { type: String, default: "" },
  cancelText: { type: String, default: "" },
  danger: { type: Boolean, default: false },
  busy: { type: Boolean, default: false },
});
const emit = defineEmits(["confirm", "cancel"]);

function onKeydown(event) {
  if (!props.open) return;
  if (event.key === "Escape") emit("cancel");
}

onMounted(() => document.addEventListener("keydown", onKeydown));
onBeforeUnmount(() => document.removeEventListener("keydown", onKeydown));
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="overlay" @click.self="emit('cancel')">
      <section class="dialog" role="alertdialog" aria-modal="true">
        <h2 class="dialog-title">{{ title }}</h2>
        <p class="dialog-body">{{ body }}</p>
        <p v-if="detail" class="dialog-detail">{{ detail }}</p>
        <div class="dialog-actions">
          <button type="button" class="button" :disabled="busy" @click="emit('cancel')">
            {{ cancelText }}
          </button>
          <button
            type="button"
            class="button"
            :class="danger ? 'button-danger' : 'button-primary'"
            :disabled="busy"
            @click="emit('confirm')"
          >
            {{ confirmText }}
          </button>
        </div>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  z-index: 110;
  display: grid;
  place-items: center;
  padding: 24px;
  background: rgba(16, 20, 28, 0.42);
}

.dialog {
  width: min(420px, 100%);
  padding: 16px 18px 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  box-shadow: 0 24px 60px rgba(16, 20, 28, 0.3);
}

.dialog-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.dialog-body {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-2);
}

.dialog-detail {
  margin: 0;
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  background: var(--surface-2);
  color: var(--text-3);
  font-size: 11px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.dialog-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 4px;
}

.button {
  padding: 6px 14px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--text);
  font-family: inherit;
  font-size: 12px;
  cursor: pointer;
}

.button:hover:not(:disabled) {
  border-color: var(--accent);
  color: var(--accent);
}

.button-primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}

.button-primary:hover:not(:disabled) {
  background: var(--accent-hover);
  border-color: var(--accent-hover);
  color: #fff;
}

.button-danger {
  background: var(--danger, #c0392b);
  border-color: var(--danger, #c0392b);
  color: #fff;
}

.button-danger:hover:not(:disabled) {
  filter: brightness(1.08);
  color: #fff;
}

.button:disabled {
  opacity: 0.55;
  cursor: default;
}
</style>
