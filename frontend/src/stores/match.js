import { defineStore } from "pinia";
import { MatchService, SettingsService, TagService } from "@backend/service";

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

// 搜索模式：一次只打一类源。
// 旧版无论点什么都会把九个源的标签查一遍，仅换封面的场景白烧流量与配额。
export const MATCH_MODES = ["all", "tags", "cover", "lyrics"];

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
    // mode 决定这次搜哪一类源：all/tags 走标签源（结果自带封面歌词标记），
    // cover/lyrics 只打对应能力，结果落在 mediaItems。
    mode: "all",
    searching: false,
    searched: false,
    candidates: [],
    failures: [],

    previewId: "",
    preview: null,
    previewLoading: false,

    // policy 是「匹配策略」的只读副本，只在整体应用时生效。
    // 字段级规则拆成两组调用：enabled+overwrite 走覆盖，enabled 不覆盖走仅补空。
    policy: { fields: {}, skipInstrumental: true },
    applying: false,
    saving: false,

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

    // ---------- 单曲匹配 ----------

    // openDialog 打开匹配面板。
    //
    // options.mode：all/tags/cover/lyrics，决定这次打哪一类源；
    // options.autoSearch：没有缓存时直接联网，省掉"再点一次搜索"。
    async openDialog(trackId, options = {}) {
      const mode = MATCH_MODES.includes(options.mode) ? options.mode : "all";
      this.dialogOpen = true;
      this.trackId = trackId;
      this.error = "";
      this.notice = null;
      this.previewId = "";
      this.preview = null;
      this.candidates = [];
      this.failures = [];
      this.searched = false;
      this.mode = mode;
      this.mediaKind = "";
      this.mediaItems = [];

      await this.loadPolicy();

      // 标签候选有内存缓存：用户刚才搜过、只是关掉了面板，再点开不该重打九个源。
      // 封面/歌词候选不缓存——它们只在内存里留一份，重新打开就是要重新挑图。
      if (mode === "all" || mode === "tags") {
        try {
          const res = await MatchService.GetCandidates(trackId);
          this.candidates = res?.candidates ?? [];
          this.failures = res?.failures ?? [];
          this.searched = this.candidates.length > 0;
        } catch {
          // 缓存读取失败等同于"没搜过"，后续搜索会重新填。
        }
      }

      if (options.autoSearch && !this.searched) await this.search(mode);
    },

    // loadPolicy 每次打开都读一次设置：用户可能刚在「匹配策略」里改过。
    async loadPolicy() {
      try {
        const settings = await SettingsService.GetSettings();
        if (settings?.match) this.policy = settings.match;
      } catch {
        // 读失败沿用上一次的副本：一次读设置失败不该把匹配整个挡住。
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

    // enabledProviderIds 按能力筛源：只把"真的能提供这类内容"的源交给后端。
    // 后端还会按能力再裁决一次，这里只是少发一批注定被跳过的 id。
    enabledProviderIds(capability = "") {
      return this.providers
        .filter((p) => p.enabled && p.configured !== false)
        .filter((p) => !capability || (p.capabilities ?? []).includes(capability))
        .filter((p) => !capability || p.activeCapabilities?.[capability] !== false)
        .map((p) => p.id);
    },

    async search(mode = this.mode) {
      if (!this.trackId || this.searching) return;
      this.mode = mode;
      this.searching = true;
      this.error = "";
      if (mode === "cover" || mode === "lyrics") {
        this.mediaKind = mode;
        this.mediaItems = [];
      }
      try {
        if (mode === "cover" || mode === "lyrics") {
          const fn = mode === "cover" ? MatchService.SearchCover : MatchService.SearchLyrics;
          this.mediaItems = (await fn(this.trackId, this.enabledProviderIds(mode))) ?? [];
          this.searched = this.mediaItems.length > 0;
          if (this.mediaItems.length === 0) {
            this.error = mode === "cover" ? "没有找到可用的封面" : "没有找到可用的歌词";
          }
          return;
        }
        const res = await MatchService.SearchCandidates(this.trackId, this.enabledProviderIds("tags"));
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

    // apply 整体应用当前预览：标签按「匹配策略」，封面歌词按策略里的同名开关。
    // 逐字段"加入"不走这里，见 applyField / applyPart。
    async apply() {
      if (!this.trackId || !this.previewId || this.applying) return null;
      this.applying = true;
      this.error = "";
      try {
        const res = await this.applyAllParts(this.trackId, this.previewId);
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

    // applyAllParts 依次写标签、封面、歌词。
    //
    // 标签拆成两批：允许覆盖的走 selected，只补空的走 fillEmpty + 字段清单。
    // 这样"某些字段别覆盖"和"某些字段根本不要"能同时表达，
    // 而不需要后端再加一套逐字段策略。
    async applyAllParts(trackId = this.trackId, candidateId = this.previewId) {
      if (!trackId || !candidateId) return null;
      const over = [];
      const fill = [];
      const rules = this.policy?.fields ?? {};
      for (const f of MATCH_FIELDS) {
        const rule = rules[f];
        if (!rule?.enabled) continue;
        (rule.overwrite ? over : fill).push(f);
      }

      let last = null;
      if (over.length > 0) {
        last = await MatchService.ApplyCandidate(trackId, candidateId, "selected", over, ["tags"]);
      }
      if (fill.length > 0) {
        last = await MatchService.ApplyCandidate(trackId, candidateId, "fillEmpty", fill, ["tags"]);
      }

      // 封面与歌词不看字段规则，只看策略里同名的两个开关（默认都开）。
      const media = [];
      if (rules.cover?.enabled !== false) media.push("cover");
      if (rules.lyrics?.enabled !== false) media.push("lyrics");
      if (media.length > 0) {
        last = await MatchService.ApplyCandidate(trackId, candidateId, "overwrite", [], media);
      }
      return last;
    },

    // applyField 把候选的某一个字段写进内存。
    // 显式点击即意图：不受「匹配策略」的 Enabled 限制，否则点了没反应更费解。
    async applyField(field, candidateId = this.previewId) {
      return this.applyPart("tags", candidateId, { fields: [field] });
    },

    // applyCover / applyLyrics 只写一类内容，供封面方框与歌词面板的"加入"按钮使用。
    async applyCover(candidateId = this.previewId) {
      return this.applyPart("cover", candidateId);
    },

    async applyLyrics(candidateId = this.previewId) {
      return this.applyPart("lyrics", candidateId);
    },

    async applyPart(part, candidateId = this.previewId, { fields = [] } = {}) {
      if (!this.trackId || !candidateId || this.applying) return null;
      this.applying = true;
      this.error = "";
      try {
        const strategy = part === "tags" ? "selected" : "overwrite";
        const res = await MatchService.ApplyCandidate(
          this.trackId,
          candidateId,
          strategy,
          fields,
          [part]
        );
        await this.afterApply(res);
        this.notice = {
          key: part === "cover" ? "media.coverStaged" : part === "lyrics" ? "media.lyricsStaged" : "match.added",
          params: {},
        };
        return res;
      } catch (err) {
        this.error = describeError(err);
        return null;
      } finally {
        this.applying = false;
      }
    },

    // saveNow 应用后立即落盘（"立即保存到文件"）。
    // 只保存当前这一首：按钮在单曲面板里，语义是"这一首就这样了"。
    async saveNow() {
      if (!this.trackId) return null;
      this.saving = true;
      try {
        const report = await TagService.SaveTracks([this.trackId], {});
        const lib = useLibraryStore();
        await lib.reload();
        await lib.refreshStats();
        // 落盘后暂存标记要清掉，否则状态栏的"未保存"会一直挂着。
        if (lib.lyricsFor === this.trackId) await lib.loadLyrics(this.trackId);
        this.notice = { key: "match.saved", params: {} };
        return report;
      } catch (err) {
        this.error = describeError(err);
        return null;
      } finally {
        this.saving = false;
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

    // searchMedia 保持旧入口，内部转给 search(mode)：媒体网格与模式搜索共用一处。
    async searchMedia(kind) {
      if (!this.trackId || this.mediaLoading) return;
      this.mediaLoading = true;
      try {
        await this.search(kind);
      } finally {
        this.mediaLoading = false;
      }
    },

    async applyMedia(candidateId) {
      if (!this.trackId || !this.mediaKind) return null;
      const kind = this.mediaKind;
      const res = await this.applyPart(kind, candidateId);
      if (res) {
        // 封面点图即定，清掉列表免得以为自己还能再选；
        // 歌词常在几条之间来回对比，清空会逼用户重搜一遍，所以保留。
        if (kind === "cover") {
          this.mediaKind = "";
          this.mediaItems = [];
        }
      }
      return res;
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
        const res = await this.applyAllParts(row.trackId, candidateId);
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
