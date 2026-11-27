<script setup>
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import { useLibraryStore } from "@/stores/library";

defineProps({
  disabled: { type: Boolean, default: false },
});

const { t } = useI18n();
const store = useLibraryStore();

const cover = computed(() => store.cover);
const loading = computed(() => store.coverLoading);

const src = computed(() =>
  cover.value?.base64 ? `data:${cover.value.mime};base64,${cover.value.base64}` : ""
);

const sizeText = computed(() => {
  const bytes = cover.value?.size ?? 0;
  if (!bytes) return "—";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`;
});

// 导出文件名默认"艺术家 - 专辑"；缺信息时回落到文件名主干。
const exportName = computed(() => {
  const track = store.detail?.track;
  const tags = store.detail?.tags ?? {};
  const base =
    tags.artist && tags.album
      ? `${tags.artist} - ${tags.album}`
      : (track?.fileName ?? "cover").replace(/\.[^.]+$/, "");
  const safe = base.replace(/[\\/:*?"<>|]/g, "_");
  const ext = cover.value?.mime === "image/png" ? "png" : "jpg";
  return `${safe}.${ext}`;
});

function pick() {
  store.pickAndSetCover();
}

function remove() {
  store.removeCover();
}

function exportFile() {
  store.exportCover(undefined, exportName.value);
}
</script>

<template>
  <div class="cover-panel">
    <div class="preview" :class="{ empty: !src }">
      <img v-if="src" :src="src" :alt="t('media.cover')" />
      <div v-else class="placeholder">
        <svg viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round">
          <rect x="4" y="6" width="24" height="20" rx="3" />
          <circle cx="11" cy="13" r="2" />
          <path d="M5 23l7-7 5 5 4-3 6 6" />
        </svg>
        <span>{{ t("media.coverNone") }}</span>
      </div>
      <span v-if="loading" class="busy">{{ t("footer.busy") }}…</span>
      <span v-else-if="cover?.staged" class="staged">{{ t("media.staged") }}</span>
    </div>

    <div class="meta">
      <span v-if="cover">{{ cover.width }}×{{ cover.height }}</span>
      <span v-if="cover">{{ cover.mime }}</span>
      <span class="mono">{{ sizeText }}</span>
    </div>

    <div class="actions">
      <button class="button button-primary" :disabled="disabled || loading" @click="pick">
        {{ cover ? t("media.replace") : t("media.pick") }}
      </button>
      <button class="button" :disabled="disabled || loading || !cover" @click="exportFile">
        {{ t("media.export") }}
      </button>
      <button class="button danger" :disabled="disabled || loading || !cover" @click="remove">
        {{ t("media.remove") }}
      </button>
    </div>

    <p class="hint">
      {{ cover?.staged ? t("media.stagedHint") : t("media.coverHint") }}
    </p>
  </div>
</template>

<style scoped>
.cover-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.preview {
  position: relative;
  aspect-ratio: 1;
  border-radius: var(--radius-md);
  border: 1px solid var(--border);
  background: var(--bg-2, rgba(0, 0, 0, 0.03));
  display: grid;
  place-items: center;
  overflow: hidden;
}

.preview img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  color: var(--text-3);
  font-size: 12px;
}

.placeholder svg {
  width: 40px;
  height: 40px;
  opacity: 0.6;
}

.busy {
  position: absolute;
  bottom: 8px;
  right: 10px;
  font-size: 11px;
  color: var(--text-3);
}

.staged {
  position: absolute;
  top: 8px;
  left: 8px;
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--accent);
  color: #fff;
  font-size: 11px;
  line-height: 1.6;
}

.meta {
  display: flex;
  gap: 10px;
  font-size: 11px;
  color: var(--text-3);
}

.actions {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

.hint {
  margin: 0;
  font-size: 11px;
  color: var(--text-3);
  line-height: 1.6;
}

.button {
  padding: 6px 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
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

.danger:hover:not(:disabled) {
  border-color: var(--danger);
  color: var(--danger);
}

.button:disabled {
  opacity: 0.5;
  cursor: default;
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
}
</style>
