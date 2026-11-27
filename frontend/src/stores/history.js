import { defineStore } from "pinia";
import { HistoryService } from "@backend/service";

import { describeError } from "@/utils/error";
import { useLibraryStore } from "@/stores/library";

const PAGE_SIZE = 30;

export const useHistoryStore = defineStore("history", {
  state: () => ({
    items: [],
    total: 0,
    loading: false,
    loadingMore: false,

    // 展开的批次及其条目。同时只展开一个：历史条目动辄几十条，
    // 全都展开会让列表变成一锅粥。
    openBatchId: 0,
    openItems: [],
    itemsLoading: false,

    stats: { batches: 0, snapshots: 0, dbBytes: 0, blobBytes: 0, totalBytes: 0, limitBytes: 0 },

    restoring: false,
    lastRestore: null,

    error: "",
    notice: null,
  }),

  getters: {
    hasMore: (state) => state.items.length < state.total,
    // usedPercent 用整数百分比，容量动辄几十 GB，小数没有意义。
    usedPercent: (state) => {
      if (!state.stats.limitBytes) return 0;
      return Math.min(100, Math.round((state.stats.totalBytes / state.stats.limitBytes) * 100));
    },
  },

  actions: {
    async load() {
      this.loading = true;
      this.error = "";
      try {
        const page = await HistoryService.List(0, PAGE_SIZE);
        this.items = page?.items ?? [];
        this.total = page?.total ?? 0;
        await this.refreshStats();
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.loading = false;
      }
    },

    async loadMore() {
      if (this.loadingMore || this.items.length >= this.total) return;
      this.loadingMore = true;
      try {
        const page = await HistoryService.List(this.items.length, PAGE_SIZE);
        const seen = new Set(this.items.map((b) => b.id));
        const fresh = (page?.items ?? []).filter((b) => !seen.has(b.id));
        this.items = [...this.items, ...fresh];
        this.total = page?.total ?? this.total;
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.loadingMore = false;
      }
    },

    async refreshStats() {
      try {
        this.stats = await HistoryService.Stats();
      } catch {
        // 统计失败不影响列表，保留上一次数字。
      }
    },

    async toggleBatch(batchId) {
      if (this.openBatchId === batchId) {
        this.openBatchId = 0;
        this.openItems = [];
        return;
      }
      this.openBatchId = batchId;
      this.openItems = [];
      this.itemsLoading = true;
      try {
        this.openItems = await HistoryService.GetItems(batchId);
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.itemsLoading = false;
      }
    },

    // restore 把整批快照写回内存暂存区。落盘仍要用户点保存，
    // 因此这里只提示"已还原到暂存区"，不说"已恢复"。
    async restore(batchId) {
      if (this.restoring) return null;
      this.restoring = true;
      this.error = "";
      this.notice = null;
      try {
        const report = await HistoryService.Restore(batchId);
        this.lastRestore = report;
        this.notice = {
          key: "history.restoreDone",
          params: {
            staged: report?.staged ?? 0,
            skipped: report?.skipped?.length ?? 0,
          },
        };

        // 还原进内存后，列表与详情都要刷新，否则界面还显示旧值。
        const lib = useLibraryStore();
        await lib.reload();
        if (lib.activeId) {
          await lib.openDetail(lib.activeId);
          await lib.loadCover(lib.activeId);
          await lib.loadLyrics(lib.activeId);
        }
        return report;
      } catch (err) {
        this.error = describeError(err);
        return null;
      } finally {
        this.restoring = false;
      }
    },

    async remove(batchId) {
      try {
        await HistoryService.Delete(batchId);
        this.items = this.items.filter((b) => b.id !== batchId);
        this.total = Math.max(0, this.total - 1);
        if (this.openBatchId === batchId) {
          this.openBatchId = 0;
          this.openItems = [];
        }
        await this.refreshStats();
      } catch (err) {
        this.error = describeError(err);
      }
    },

    async clear() {
      try {
        await HistoryService.Clear();
        this.items = [];
        this.total = 0;
        this.openBatchId = 0;
        this.openItems = [];
        await this.refreshStats();
      } catch (err) {
        this.error = describeError(err);
      }
    },

    async openPath() {
      try {
        return await HistoryService.GetPath();
      } catch (err) {
        this.error = describeError(err);
        return "";
      }
    },
  },
});
