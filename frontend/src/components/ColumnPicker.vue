<script setup>
import { useI18n } from "vue-i18n";

import { useColumnsStore } from "@/stores/columns";
import { COLUMN_BY_KEY } from "@/utils/columns";

const props = defineProps({
  open: { type: Boolean, default: false },
});

const emit = defineEmits(["close"]);
const { t } = useI18n();
const columns = useColumnsStore();
</script>

<template>
  <div v-if="open" class="overlay" @click.self="emit('close')">
    <div class="dialog">
      <header class="head">
        <div>
          <h2 class="title">{{ t("lib.columns") }}</h2>
          <p class="sub">{{ t("lib.columnsHint") }}</p>
        </div>
        <button class="close" @click="emit('close')">×</button>
      </header>

      <div class="mode-row">
        <span class="mode-label">{{ t("lib.columnWidthMode") }}</span>
        <div class="mode-switch">
          <button
            class="mode"
            :class="{ on: columns.widthMode === 'auto' }"
            @click="columns.setWidthMode('auto')"
          >
            {{ t("lib.columnWidthAuto") }}
          </button>
          <button
            class="mode"
            :class="{ on: columns.widthMode === 'fixed' }"
            @click="columns.setWidthMode('fixed')"
          >
            {{ t("lib.columnWidthFixed") }}
          </button>
        </div>
      </div>

      <ul class="list">
        <li v-for="key in columns.all" :key="key" class="item">
          <label class="pick">
            <input
              type="checkbox"
              :checked="columns.visible.includes(key)"
              @change="columns.toggleVisible(key, $event.target.checked)"
            />
            <span>{{ t(COLUMN_BY_KEY[key].label) }}</span>
          </label>
          <span class="ops">
            <button
              class="mini"
              :disabled="key === columns.all[0]"
              @click="columns.move(key, -1)"
            >↑</button>
            <button
              class="mini"
              :disabled="key === columns.all[columns.all.length - 1]"
              @click="columns.move(key, 1)"
            >↓</button>
          </span>
        </li>
      </ul>

      <footer class="foot">
        <button class="button" @click="columns.reset()">{{ t("lib.columnsReset") }}</button>
        <button class="button button-primary" @click="emit('close')">{{ t("lib.columnsConfirm") }}</button>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  z-index: 50;
  display: grid;
  place-items: center;
  background: rgba(0, 0, 0, 0.35);
}

.dialog {
  width: 420px;
  max-height: 80vh;
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.25);
}

.head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: 14px 16px;
  border-bottom: 1px solid var(--border);
}

.title {
  margin: 0;
  font-size: 14px;
}

.sub {
  margin: 4px 0 0;
  font-size: 11px;
  color: var(--text-2);
}

.close {
  border: none;
  background: transparent;
  color: var(--text-3);
  font-size: 20px;
  line-height: 1;
  cursor: pointer;
}

.mode-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 16px;
  border-bottom: 1px solid var(--border);
}

.mode-label {
  font-size: 12px;
  color: var(--text-2);
}

.mode-switch {
  display: inline-flex;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  overflow: hidden;
}

.mode {
  padding: 4px 10px;
  border: 0;
  background: var(--surface);
  color: var(--text-2);
  font-size: 11px;
  cursor: pointer;
}

.mode + .mode {
  border-left: 1px solid var(--border);
}

.mode.on {
  background: var(--accent-soft);
  color: var(--accent);
}

.list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  list-style: none;
  margin: 0;
  padding: 8px 12px;
}

.item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 6px;
  border-radius: var(--radius-sm);
  font-size: 12px;
}

.item:hover {
  background: var(--surface-2);
}

.pick {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
}

.ops {
  display: inline-flex;
  gap: 4px;
}

.mini {
  width: 22px;
  height: 20px;
  border: 1px solid var(--border);
  border-radius: 4px;
  background: var(--surface);
  color: var(--text-2);
  font-size: 11px;
  cursor: pointer;
}

.mini:disabled {
  opacity: 0.35;
  cursor: default;
}

.foot {
  display: flex;
  justify-content: space-between;
  padding: 10px 16px;
  border-top: 1px solid var(--border);
}

.button {
  padding: 6px 14px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  cursor: pointer;
}

.button-primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}
</style>
