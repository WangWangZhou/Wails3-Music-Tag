<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import BatchEditDialog from "@/components/BatchEditDialog.vue";
import ColumnPicker from "@/components/ColumnPicker.vue";
import ConvertDialog from "@/components/ConvertDialog.vue";
import IconButton from "@/components/IconButton.vue";
import MatchDialog from "@/components/MatchDialog.vue";
import RenameDialog from "@/components/RenameDialog.vue";
import TrackTable from "@/components/TrackTable.vue";
import TagEditor from "@/components/TagEditor.vue";
import { useColumnsStore } from "@/stores/columns";
import { useLibraryStore } from "@/stores/library";
import { useMatchStore } from "@/stores/match";
import { useToastStore } from "@/stores/toast";
import { useRouter } from "vue-router";

const { t } = useI18n();
const store = useLibraryStore();
const columns = useColumnsStore();
const match = useMatchStore();
const toast = useToastStore();
const router = useRouter();

const keywordInput = ref("");
const batchOpen = ref(false);
const renameOpen = ref(false);
const matchOpen = ref(false);
const quickMediaKind = ref("");
const convertOpen = ref(false);
const columnsOpen = ref(false);
const batchMatching = ref(false);

// 标签页里的"网络封面/歌词"快捷入口：打开同一个匹配对话框，
// 但直接切到媒体检索，用户不必先搜一遍候选。
function openQuickMedia(kind) {
  if (!store.activeId) return;
  quickMediaKind.value = kind;
  matchOpen.value = true;
}
// savePreview 非空时显示确认条：先让用户看到"将写入几条、跳过几条"，
// 再决定是否落盘。批量保存是少数不可撤销的操作。
const savePreview = ref(null);
let debounceTimer = null;

const formats = [
  { value: "", labelKey: "lib.allFormats" },
  { value: "mp3", label: "MP3" },
  { value: "flac", label: "FLAC" },
  { value: "m4a", label: "M4A" },
  { value: "wav", label: "WAV" },
  { value: "ogg", label: "OGG" },
  { value: "ape", label: "APE" },
  { value: "wma", label: "WMA" },
];

const showEmpty = computed(() => !store.loading && store.total === 0);

// 输入即筛，但必须防抖：每敲一个字符就跨一次绑定做全量过滤，
// 在一万首的曲库上会明显掉帧。
watch(keywordInput, (value) => {
  if (debounceTimer) clearTimeout(debounceTimer);
  debounceTimer = setTimeout(() => {
    store.setKeyword(value.trim());
  }, 220);
});

// 提示不再占据表格上方的固定高度：消息到了右下角 toast 与状态栏，
// error 仍留在 store 里供其他组件读取，只是不再渲染横幅。
watch(
  () => store.error,
  (value) => {
    if (value) toast.error(value);
  }
);
watch(
  () => store.notice,
  (value) => {
    if (value) toast.ok(t(value.key, value.params));
  }
);

onMounted(async () => {
  columns.syncFromSettings();
  store.bindEvents();
  await store.reload();
});

onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer);
  store.unbindEvents();
});

async function requestSave() {
  const res = await store.previewSave();
  if (!res) return;
  if ((res.willWrite ?? []).length === 0) {
    store.error = t("lib.nothingToSave");
    return;
  }
  savePreview.value = res;
}

async function confirmSave() {
  const ids = (savePreview.value?.willWrite ?? []).map((track) => track.id);
  savePreview.value = null;
  if (ids.length > 0) await store.saveIds(ids);
}

// openMatch 针对当前选中的那一首。匹配只改内存，需要用户再点保存。
function openMatch() {
  if (!store.activeId) return;
  matchOpen.value = true;
}

// startBatchMatch 只收集候选，随后把用户带到复核队列逐条确认。
// 中途取消也照样跳转：已收集的候选仍然可用，不该白跑一趟。
async function startBatchMatch() {
  if (batchMatching.value || store.selected.length === 0) return;
  batchMatching.value = true;
  try {
    const report = await match.startBatch([...store.selected]);
    if (report) await router.push("/match");
  } finally {
    batchMatching.value = false;
  }
}
</script>

<template>
  <div class="workspace">
    <div class="main">
      <div class="toolbar">
        <div class="toolbar-left">
          <IconButton name="addFolder" primary :title="t('lib.addFolder')" :disabled="store.importing" @click="store.importFolder()" />
          <IconButton name="addFiles" :title="t('lib.addFiles')" :disabled="store.importing" @click="store.importFiles()" />
          <IconButton name="remove" :title="t('lib.remove')" :disabled="store.selected.length === 0" @click="store.removeSelected()" />
          <IconButton name="batch" :title="t('batch.open')" :disabled="store.selected.length === 0" @click="batchOpen = true" />
          <IconButton name="rename" :title="t('rename.open')" :disabled="store.selected.length === 0" @click="renameOpen = true" />
          <IconButton name="convert" :title="t('convert.open')" :disabled="!store.activeId && store.selected.length === 0" @click="convertOpen = true" />
          <IconButton name="match" :title="t('match.open')" :disabled="!store.activeId" @click="openMatch" />
          <IconButton
            name="batchMatch"
            :title="batchMatching ? t('match.batchRunning') : t('match.batch')"
            :disabled="store.selected.length === 0 || batchMatching"
            @click="startBatchMatch"
          />
          <IconButton
            name="save"
            :title="t('lib.saveSelected')"
            :disabled="store.selected.length === 0 || store.saving"
            @click="requestSave"
          />
          <IconButton name="clear" :title="t('lib.clear')" :disabled="store.total === 0" @click="store.clearLibrary()" />
          <IconButton name="columns" :title="t('lib.columns')" @click="columnsOpen = true" />
        </div>

        <div class="toolbar-right">
          <input
            v-model="keywordInput"
            class="search"
            type="search"
            :placeholder="t('lib.search')"
          />
          <select
            class="select"
            :value="store.formatFilter"
            @change="store.setFormatFilter($event.target.value)"
          >
            <option v-for="f in formats" :key="f.value" :value="f.value">
              {{ f.labelKey ? t(f.labelKey) : f.label }}
            </option>
          </select>
          <button
            class="button toggle"
            :class="{ on: store.dirtyOnly }"
            @click="store.toggleDirtyOnly()"
          >
            {{ t("lib.dirtyOnly") }}
          </button>
        </div>
      </div>

      <div v-if="savePreview" class="confirm">
        <div class="confirm-text">
          <strong>{{ t("lib.confirmSaveTitle") }}</strong>
          <span>
            {{ t("lib.confirmSaveBody", {
              ok: savePreview.willWrite.length,
              skip: savePreview.skipped.length,
            }) }}
          </span>
          <span v-if="savePreview.skipped.length" class="confirm-reason">
            {{ savePreview.skipped[0].reason }}
          </span>
        </div>
        <div class="confirm-actions">
          <button class="button" @click="savePreview = null">{{ t("lib.cancel") }}</button>
          <button class="button button-primary" @click="confirmSave">{{ t("lib.confirm") }}</button>
        </div>
      </div>

      <section v-if="showEmpty" class="empty">
        <button
          id="libraryDropZone"
          type="button"
          class="drop-zone"
          data-file-drop-target
          :title="t('lib.dropHint')"
          @click="store.importFolder()"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8">
            <path d="M12 3v12m0 0 4-4m-4 4-4-4" />
            <path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
          </svg>
          <span>{{ t("lib.dropHint") }}</span>
        </button>
        <p class="empty-desc">{{ t("empty.desc") }}</p>
        <div class="empty-actions">
          <button class="button button-primary" @click="store.importFolder()">
            {{ t("empty.addFolder") }}
          </button>
          <button class="button" @click="store.importFiles()">{{ t("empty.addFiles") }}</button>
        </div>
      </section>

      <TrackTable
        v-else
        :items="store.items"
        :total="store.total"
        :selected="store.selectedSet"
        :active-id="store.activeId"
        :sort-by="store.sortBy"
        :desc="store.desc"
        :loading="store.loading"
        :loading-more="store.loadingMore"
        @activate="store.activate"
        @toggle-select="store.toggleSelect"
        @select-all="store.selectAllVisible"
        @sort="store.setSort"
        @load-more="store.loadMore"
      />
    </div>

    <TagEditor
      :detail="store.detail"
      :loading="store.detailLoading"
      :saving="store.saving"
      @patch="store.patchField"
      @save="store.save"
      @discard="store.discardChanges"
      @quick-media="openQuickMedia"
    />

    <ColumnPicker :open="columnsOpen" @close="columnsOpen = false" />
    <BatchEditDialog
      :open="batchOpen"
      :count="store.selected.length"
      @close="batchOpen = false"
    />
    <RenameDialog
      :open="renameOpen"
      :ids="store.selected"
      :count="store.selected.length"
      @close="renameOpen = false"
    />
    <MatchDialog
      :open="matchOpen"
      :track-id="store.activeId"
      :initial-media="quickMediaKind"
      @close="
        matchOpen = false;
        quickMediaKind = '';
      "
    />
    <ConvertDialog
      :open="convertOpen"
      :ids="store.selected.length > 0 ? store.selected : store.activeId ? [store.activeId] : []"
      @close="convertOpen = false"
    />
  </div>
</template>

<style scoped>
.workspace {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 372px;
  gap: 14px;
  padding: 14px 16px;
  min-height: 0;
  height: 100%;
  box-sizing: border-box;
}

.main {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
  min-width: 0;
  position: relative;
}

.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex: none;
  flex-wrap: wrap;
}

.toolbar-left,
.toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.search {
  width: 240px;
  padding: 6px 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
}

.search:focus {
  outline: none;
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.select {
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
}

.button {
  padding: 6px 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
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

.button:disabled {
  opacity: 0.5;
  cursor: default;
}

.toggle.on {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft);
}

.confirm {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--accent);
  background: var(--accent-soft);
  flex: none;
  flex-wrap: wrap;
}

.confirm-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 12px;
  color: var(--text-2);
}

.confirm-text strong {
  color: var(--text);
  font-size: 12px;
}

.confirm-reason {
  color: var(--text-3);
  font-size: 11px;
}

.confirm-actions {
  display: flex;
  gap: 8px;
}

.empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 40px 24px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
}

.empty-desc {
  margin: 0 0 18px;
  max-width: 420px;
  color: var(--text-2);
  font-size: 13px;
}

/* 拖放提示只在空库出现：有文件时不再有半透明的覆盖层挡住表格。 */
.drop-zone {
  width: 400px;
  max-width: 100%;
  height: 193px;
  padding: 12px 16px;
  margin: 0 0 14px;
  align-self: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border: 3px dashed var(--border-strong);
  border-radius: var(--radius-lg);
  background: var(--surface-2);
  color: var(--text-3);
  font-size: 12px;
  text-align: center;
}

.drop-zone:hover:not(:disabled) {
  border-color: var(--accent);
  color: var(--accent);
}

.drop-zone svg {
  width: 22px;
  height: 22px;
}

.drop-zone.file-drop-target-active,
.drop-zone.file-drop-target-active:hover {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent);
}

.empty-actions {
  display: flex;
  gap: 10px;
}

/* 窄窗口折叠为单列：编辑器跑到列表下方，避免挤压表格列宽。 */
@media (max-width: 1080px) {
  .workspace {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: minmax(320px, 1fr) auto;
  }
}
</style>
