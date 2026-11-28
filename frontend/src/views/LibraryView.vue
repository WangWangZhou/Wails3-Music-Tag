<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import BatchEditDialog from "@/components/BatchEditDialog.vue";
import ColumnPicker from "@/components/ColumnPicker.vue";
import ConfirmDialog from "@/components/ConfirmDialog.vue";
import ContextMenu from "@/components/ContextMenu.vue";
import ConvertDialog from "@/components/ConvertDialog.vue";
import IconButton from "@/components/IconButton.vue";
import MatchDialog from "@/components/MatchDialog.vue";
import RenameDialog from "@/components/RenameDialog.vue";
import SettingsMenu from "@/components/SettingsMenu.vue";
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
// convertIds 由右键菜单显式指定目标：空数组时回落到"选区或当前行"。
const convertIds = ref([]);
const columnsOpen = ref(false);
const batchMatching = ref(false);

// ---------- 右键菜单 ----------
const menu = ref({ open: false, x: 0, y: 0, id: "" });
// 右键作用的对象：点在多选内的行上就作用于整个选区，
// 点在选区外的行上则先把选区切成这一行（与文件管理器的习惯一致）。
const menuTargets = computed(() => {
  const id = menu.value.id;
  if (!id) return [];
  return store.selected.includes(id) ? [...store.selected] : [id];
});

const menuItems = computed(() => {
  const row = store.items.find((item) => item.id === menu.value.id);
  return [
    { key: "save", label: t("ctx.save"), disabled: !row?.dirty },
    { key: "clearTags", label: t("ctx.clearTags") },
    { key: "reload", label: t("ctx.reload") },
    { key: "convert", label: t("ctx.convert") },
    { key: "history", label: t("ctx.history") },
    { divider: true },
    { key: "rename", label: t("ctx.rename") },
    { key: "remove", label: t("ctx.remove") },
    { key: "deleteFile", label: t("ctx.deleteFile"), danger: true },
    { key: "reveal", label: t("ctx.reveal") },
  ];
});

// ---------- 确认框 ----------
// kind: clear（清除标签）/ reload（重读标签）/ delete（移入回收站）/ permanent（永久删除）
const pending = ref(null);
const confirmBusy = ref(false);

const confirmConfig = computed(() => {
  const p = pending.value;
  const n = p?.ids?.length ?? 0;
  if (!p) return { title: "", body: "", detail: "", confirm: "", danger: false };
  if (p.kind === "clear") {
    return {
      title: t("confirm.clearTagsTitle"),
      body: t("confirm.clearTagsBody", { n }),
      detail: "",
      confirm: t("confirm.clearTagsOk"),
      danger: false,
    };
  }
  if (p.kind === "reload") {
    return {
      title: t("confirm.reloadTitle"),
      body: t("confirm.reloadBody", { n }),
      detail: "",
      confirm: t("confirm.reloadOk"),
      danger: false,
    };
  }
  if (p.kind === "permanent") {
    return {
      title: t("confirm.permanentTitle"),
      body: t("confirm.permanentBody", { n }),
      detail: p.detail || "",
      confirm: t("confirm.permanentOk"),
      danger: true,
    };
  }
  return {
    title: t("confirm.deleteFileTitle"),
    body: t("confirm.deleteFileBody", { n }),
    detail: p.detail || "",
    confirm: t("confirm.deleteFileOk"),
    danger: true,
  };
});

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

// ---------- 行内重命名 ----------
// 文件名列被隐藏时行内编辑器无处落脚，先把它显示出来，
// 否则用户点了"重命名"什么都没发生。
function ensureFileNameColumn() {
  if (!columns.shown.includes("fileName")) columns.toggleVisible("fileName", true);
}

function startInlineRename() {
  const ids = [...store.selected];
  if (ids.length === 0) return;
  ensureFileNameColumn();
  store.beginRename(ids, ids[ids.length - 1]);
}

function startRowRename(id) {
  ensureFileNameColumn();
  store.beginRename([id], id);
}

// ---------- 右键菜单 ----------
async function openRowMenu({ id, x, y }) {
  // 右键作用在选区外的一行上时，先把选区切成它：否则菜单里的
  // "删除文件"会作用到用户根本没在看的那些行上。
  if (!store.selected.includes(id)) store.selected = [id];
  if (store.activeId !== id) await store.activate(id);
  menu.value = { open: true, x, y, id };
}

async function runMenuAction(key) {
  const ids = menuTargets.value;
  const id = menu.value.id;
  const row = store.items.find((item) => item.id === id);

  switch (key) {
    case "save":
      await store.saveOne(id);
      break;
    case "clearTags":
      pending.value = { kind: "clear", ids, detail: "" };
      break;
    case "reload": {
      const dirty = ids.some((tid) => store.items.find((item) => item.id === tid)?.dirty);
      if (dirty) pending.value = { kind: "reload", ids, detail: "" };
      else await store.reloadTracks(ids);
      break;
    }
    case "convert":
      convertIds.value = ids;
      convertOpen.value = true;
      break;
    case "history":
      await router.push("/history");
      break;
    case "rename":
      startRowRename(id);
      break;
    case "remove":
      await store.removeIds(ids);
      break;
    case "deleteFile":
      pending.value = { kind: "delete", ids, detail: row?.path || "" };
      break;
    case "reveal":
      await store.revealFile(row?.path);
      break;
  }
}

async function confirmAction() {
  const p = pending.value;
  if (!p || confirmBusy.value) return;
  confirmBusy.value = true;
  try {
    if (p.kind === "clear") {
      await store.clearTags(p.ids);
      pending.value = null;
    } else if (p.kind === "reload") {
      await store.reloadTracks(p.ids);
      pending.value = null;
    } else if (p.kind === "delete") {
      const report = await store.deleteFiles(p.ids, false);
      if (report?.trashUnavailable) {
        // 回收站不可用时不擅自永久删除，追问一次；用户取消则什么都不发生。
        pending.value = {
          kind: "permanent",
          ids: p.ids,
          detail: report.errors?.[0]?.reason || "",
        };
      } else {
        pending.value = null;
      }
    } else if (p.kind === "permanent") {
      await store.deleteFiles(p.ids, true);
      pending.value = null;
    }
  } finally {
    confirmBusy.value = false;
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
          <IconButton name="batchRename" :title="t('rename.open')" :disabled="store.selected.length === 0" @click="renameOpen = true" />
          <IconButton name="rename" :title="t('lib.rename')" :disabled="store.selected.length === 0" @click="startInlineRename" />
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
          <SettingsMenu />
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
        :list-key="store.listKey"
        :rename-editing="store.renameEditing"
        :rename-drafts="store.renameDrafts"
        :rename-errors="store.renameErrors"
        :rename-focus-id="store.renameFocusId"
        @activate="store.activate"
        @toggle-select="store.toggleSelect"
        @select-all="store.selectAllVisible"
        @sort="store.setSort"
        @load-more="store.loadMore"
        @rename-input="store.setRenameDraft"
        @rename-commit="store.commitRename"
        @rename-cancel="store.cancelRename"
        @row-menu="openRowMenu"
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
      :ids="
        convertIds.length
          ? convertIds
          : store.selected.length > 0
            ? store.selected
            : store.activeId
              ? [store.activeId]
              : []
      "
      @close="
        convertOpen = false;
        convertIds = [];
      "
    />

    <ContextMenu
      :open="menu.open"
      :x="menu.x"
      :y="menu.y"
      :items="menuItems"
      @select="runMenuAction"
      @close="menu.open = false"
    />

    <ConfirmDialog
      :open="Boolean(pending)"
      :title="confirmConfig.title"
      :body="confirmConfig.body"
      :detail="confirmConfig.detail"
      :confirm-text="confirmConfig.confirm"
      :cancel-text="t('lib.cancel')"
      :danger="confirmConfig.danger"
      :busy="confirmBusy"
      @confirm="confirmAction"
      @cancel="pending = null"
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

/* 窗口变窄时工具栏会折成两行，space-between 对只有一个子项的第二行失效，
   齿轮就会掉到左边。auto 外边距让右侧控件组无论在第几行都贴着右边。 */
.toolbar-right {
  margin-left: auto;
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
