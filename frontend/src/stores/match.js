import { defineStore } from "pinia";
import { MatchService } from "@backend/service";

import { describeError } from "@/utils/error";
import { useLibraryStore } from "@/stores/library";
import { useSettingsStore } from "@/stores/settings";

// 可勾选字段就是 TagFields 的全部文本与数字字段。
// 顺序与编辑面板一致，用户不必在两处记住两套顺序。
export const MATCH_FIELDS = [
  "title",
  "artist",
  "album",
  "albumArtist",
  "composer",
  "lyricist",
  "genre",
  "year",
  "trackNumber",
  "trackTotal",
  "discNumber",
  "discTotal",
  "comment",
];

// 默认策略是"全量覆盖"：用户点了匹配并选中一条候选，
// 说明他认可这条数据；默认改成"仅补空"会让"匹配成功但界面没变化"。
export const DEFAULT_STRATEGY = "overwrite";

const emptyReport = () => ({
  total: 0,
  matched: 0,
  noCandidate: 0,
  failed: [],
  noResult: [],
  cancelled: false,
});

export const useMatchStore = defineStore("match", {
  state: () => ({
    providers: [],
    providersLoading: false,
    providersError: "",

    // ---------- 单曲匹配 ----------
    dialogOpen: false,
    trackId: "",
    searching: false,
    searched: false,
    candidates: [],
    failures: [],

    previewId: "",
    preview: null,
    previewLoading: false,

    strategy: DEFAULT_STRATEGY,
    fields: [...MATCH_FIELDS],
    applying: false,

    // ---------- 只为歌词/封面检索 ----------
    mediaKind: "",
    mediaItems: [],
    mediaLoading: false,

    // ---------- 批量复核队列 ----------
    queue: [],
    queueIndex: 0,
    batchRunning: false,
    report: emptyReport(),

    error: "",
    notice: null,
  }),

  getters: {
    // 当前对话框对应的曲目，标题栏要用。
    activeTrack(state) {
      const lib = useLibraryStore();
      return (
        lib.items.find((item) => item.id === state.trackId) ||
        (lib.detail?.track?.id === state.trackId ? lib.detail.track : null)
      );
    },
    current(state) {
      return state.queue[state.queueIndex] || null;
    },
    queueDone(state) {
      return state.queue.filter((item) => item.status !== "pending").length;
    },
    queueRemaining(state) {
      return state.queue.filter((item) => item.status === "pending").length;
    },
    previewTags(state) {
      return state.preview?.tags ?? null;
    },
    // currentTags 是"当前曲目磁盘上的字段"，用来在预览里做左右对比。
    // 取不到时返回 null，界面显示"—"而不是拿空对象冒充。
    currentTags(state) {
      const lib = useLibraryStore();
      if (lib.detail?.track?.id === state.trackId) return lib.detail.tags ?? null;
      return null;
    },
  },

  actions: {
    // ---------- 数据源 ----------

    async loadProviders() {
      this.providersLoading = true;
      this.providersError = "";
      try {
        this.providers = await MatchService.ListProviders();
      } catch (err) {
        this.providersError = describeError(err);
      } finally {
        this.providersLoading = false;
      }
    },

    // saveProviders 整份提交启用集合与顺序：后端按"全集覆盖"处理，
    // 不需要前端算增量，也就不会出现"启用了但列表里没它"的状态。
    async saveProviders(enabled, order) {
      try {
        this.providers = await MatchService.UpdateProviders(enabled, order);
        this.providersError = "";
        return true;
      } catch (err) {
        this.providersError = describeError(err);
        return false;
      }
    },

    // toggleCapability 先本地翻转按钮，再写设置、再用后端结果校正。
    // 等后端往返完成才变色会让用户以为点击没生效；失败时必须回滚。
    async toggleCapability(id, cap, on) {
      const settings = useSettingsStore();
      const provider = this.providers.find((p) => p.id === id);
      const previous = provider?.activeCapabilities?.[cap] !== false;
      if (provider) {
        provider.activeCapabilities = { ...provider.activeCapabilities, [cap]: on };
      }
      const ok = await settings.setProviderCapability(id, cap, on);
      if (!ok) {
        if (provider) {
          provider.activeCapabilities = { ...provider.activeCapabilities, [cap]: previous };
        }
        return false;
      }
      await this.loadProviders();
      return true;
    },

    async setProviderKey(id, key) {
      try {
        this.providers = await MatchService.SetProviderKey(id, key);
        this.providersError = "";
        return true;
      } catch (err) {
        this.providersError = describeError(err);
        return false;
      }
    },

    async resetProviders() {
      try {
        this.providers = await MatchService.ResetProviders();
        this.providersError = "";
        return true;
      } catch (err) {
        this.providersError = describeError(err);
        return false;
      }
    },

    // 只把勾选且配置就绪的源交给后端。后端仍会按能力与条数再做一次裁决，
    // 前端这一层只是少发一批注定被跳过的 id。
    enabledProviderIds() {
      return this.providers
        .filter((p) => p.enabled && p.configured !== false)
        .map((p) => p.id);
    },

    // ---------- 单曲匹配 ----------

    async openDialog(trackId) {
      this.dialogOpen = true;
      this.trackId = trackId;
      this.error = "";
      this.notice = null;
      this.previewId = "";
      this.preview = null;
      this.candidates = [];
      this.failures = [];
      this.searched = false;
      this.mediaKind = "";
      this.mediaItems = [];

      // 先取缓存：用户刚才搜过、只是关掉了面板，再点开不该重新打九个源。
      try {
        const res = await MatchService.GetCandidates(trackId);
        this.candidates = res?.candidates ?? [];
        this.failures = res?.failures ?? [];
        this.searched = this.candidates.length > 0;
      } catch {
        // 缓存读取失败等同于"没搜过"，后续搜索会重新填。
      }
    },

    closeDialog() {
      this.dialogOpen = false;
      this.trackId = "";
      this.preview = null;
      this.previewId = "";
      this.mediaKind = "";
      this.mediaItems = [];
    },

    async search() {
      if (!this.trackId || this.searching) return;
      this.searching = true;
      this.error = "";
      try {
        const res = await MatchService.SearchCandidates(this.trackId, this.enabledProviderIds());
        this.candidates = res?.candidates ?? [];
        this.failures = res?.failures ?? [];
        this.searched = true;
        if (this.candidates.length === 0 && this.failures.length > 0) {
          this.error = this.failureText();
        }
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.searching = false;
      }
    },

    failureText() {
      const first = this.failures[0];
      if (!first) return "";
      const name = first.providerName || first.providerId;
      return `${name}：${first.reason}`;
    },

    async previewCandidate(candidateId) {
      if (this.previewId === candidateId && this.preview) return;
      this.previewId = candidateId;
      this.previewLoading = true;
      this.preview = null;
      try {
        this.preview = await MatchService.PreviewCandidate(this.trackId, candidateId);
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.previewLoading = false;
      }
    },

    toggleField(field) {
      const i = this.fields.indexOf(field);
      if (i >= 0) this.fields.splice(i, 1);
      else this.fields.push(field);
    },

    selectAllFields() {
      this.fields = [...MATCH_FIELDS];
    },

    clearAllFields() {
      this.fields = [];
    },

    async apply(useStrategy = this.strategy) {
      if (!this.trackId || !this.previewId || this.applying) return null;
      if (useStrategy === "selected" && this.fields.length === 0) {
        this.error = "请至少勾选一个要写入的字段";
        return null;
      }

      this.applying = true;
      this.error = "";
      try {
        const res = await MatchService.ApplyCandidate(
          this.trackId,
          this.previewId,
          useStrategy,
          this.fields
        );
        await this.afterApply(res);
        this.notice = { key: "match.applied", params: { n: res?.applied?.length ?? 0 } };
        return res;
      } catch (err) {
        this.error = describeError(err);
        return null;
      } finally {
        this.applying = false;
      }
    },

    // afterApply 把"暂存后的曲目详情"同步进曲库 store。
    // 匹配与手动编辑共用同一套脏标记逻辑，界面才不会两套状态。
    async afterApply(res) {
      const lib = useLibraryStore();
      if (res?.track) lib.mergeRow(res.track);
      if (lib.activeId === this.trackId) {
        await lib.openDetail(this.trackId);
        await lib.loadCover(this.trackId);
        await lib.loadLyrics(this.trackId);
      }
      await lib.refreshStats();
    },

    // ---------- 只为歌词 / 封面 ----------

    async searchMedia(kind) {
      if (!this.trackId || this.mediaLoading) return;
      this.mediaKind = kind;
      this.mediaLoading = true;
      this.mediaItems = [];
      this.error = "";
      try {
        const fn = kind === "cover" ? MatchService.SearchCover : MatchService.SearchLyrics;
        this.mediaItems = await fn(this.trackId, this.enabledProviderIds());
        if (this.mediaItems.length === 0) {
          this.error = kind === "cover" ? "没有找到可用的封面" : "没有找到可用的歌词";
        }
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.mediaLoading = false;
      }
    },

    async applyMedia(candidateId) {
      if (!this.trackId || !this.mediaKind) return null;
      this.mediaLoading = true;
      this.error = "";
      try {
        const res = await MatchService.ApplyMedia(this.trackId, candidateId, this.mediaKind);
        await this.afterApply(res);
        this.notice = {
          key: this.mediaKind === "cover" ? "media.coverStaged" : "media.lyricsStaged",
          params: {},
        };
        this.mediaKind = "";
        this.mediaItems = [];
        return res;
      } catch (err) {
        this.error = describeError(err);
        return null;
      } finally {
        this.mediaLoading = false;
      }
    },

    // ---------- 批量收集 + 复核队列 ----------

    // startBatch 只收集候选，不动任何标签。
    // 收完之后逐条放进 queue，由用户在复核界面确认再应用。
    async startBatch(ids) {
      if (ids.length === 0 || this.batchRunning) return null;
      this.batchRunning = true;
      this.error = "";
      this.notice = null;
      this.queue = [];
      this.queueIndex = 0;
      this.report = emptyReport();

      try {
        // 传 0 让后端用设置里的 searchLimit，避免界面里再存一份上限。
        const report = await MatchService.StartBatchMatch(ids, this.enabledProviderIds(), 0);
        this.report = report ?? emptyReport();

        const lib = useLibraryStore();
        const rows = [];
        for (const id of ids) {
          const track = lib.items.find((item) => item.id === id);
          // noResult 里的曲目也进队列：用户需要看到"这几首没找到"，
          // 而不是默默少了几行、之后才发现漏了。
          rows.push({
            trackId: id,
            title: track?.title || track?.fileName || id,
            artist: track?.artist || "",
            status: "pending",
            candidateCount: 0,
            pickedId: "",
            applied: false,
          });
        }

        // 逐条取缓存里的候选。这里不再发网络请求，只是回读内存，
        // 几十上百次调用都在同一个进程里完成。
        for (const row of rows) {
          try {
            const res = await MatchService.GetCandidates(row.trackId);
            row.candidateCount = res?.candidates?.length ?? 0;
            if (row.candidateCount === 0) row.status = "noCandidate";
          } catch {
            row.status = "noCandidate";
          }
        }
        this.queue = rows;
        this.queueIndex = 0;
        return this.report;
      } catch (err) {
        this.error = describeError(err);
        return null;
      } finally {
        this.batchRunning = false;
      }
    },

    clearQueue() {
      this.queue = [];
      this.queueIndex = 0;
      this.report = emptyReport();
    },

    goTo(index) {
      if (index < 0 || index >= this.queue.length) return;
      this.queueIndex = index;
    },

    // loadRowCandidates 按需取某一行的候选。首次进入某行才回读内存缓存，
    // 上百行的曲库若一次性展开会把绑定层调用排成一条长队。
    async loadRowCandidates(row) {
      if (!row) return [];
      if (row.candidates) return row.candidates;
      try {
        const res = await MatchService.GetCandidates(row.trackId);
        row.candidates = res?.candidates ?? [];
        row.failures = res?.failures ?? [];
        row.candidateCount = row.candidates.length;
        if (row.candidateCount === 0 && row.status === "pending") row.status = "noCandidate";
      } catch {
        row.candidates = [];
      }
      return row.candidates;
    },

    // previewQueueCandidate 加载当前行某条候选的完整内容（含封面歌词）。
    async previewQueueCandidate(row, candidateId) {
      if (!row || !candidateId) return null;
      this.previewLoading = true;
      this.error = "";
      try {
        this.trackId = row.trackId;
        this.previewId = candidateId;
        this.preview = await MatchService.PreviewCandidate(row.trackId, candidateId);
        return this.preview;
      } catch (err) {
        this.error = describeError(err);
        this.preview = null;
        return null;
      } finally {
        this.previewLoading = false;
      }
    },

    nextPending() {
      for (let i = 0; i < this.queue.length; i += 1) {
        if (this.queue[i].status === "pending") {
          this.queueIndex = i;
          return;
        }
      }
    },

    markCurrent(status) {
      const row = this.queue[this.queueIndex];
      if (!row) return;
      row.status = status;
      this.nextPending();
    },

    // applyToCurrent 把队列里这一条选中的候选应用进内存（不写盘）。
    async applyToCurrent(candidateId) {
      const row = this.queue[this.queueIndex];
      if (!row || !candidateId) return null;
      this.error = "";
      try {
        const res = await MatchService.ApplyCandidate(row.trackId, candidateId, this.strategy, this.fields);
        row.pickedId = candidateId;
        row.applied = true;
        row.status = "applied";
        await this.afterApply(res);
        this.nextPending();
        return res;
      } catch (err) {
        this.error = describeError(err);
        row.status = "failed";
        return null;
      }
    },
  },
});
