import { defineStore } from "pinia";
import { Events } from "@wailsio/runtime";
import { LibraryService, MediaService, RenameService, SystemService, TagService } from "@backend/service";
import { TaskDone, TaskProgress } from "@events";

import { describeError } from "@/utils/error";

// 一次取 300 行。太小会让滚动频繁触发分页，太大则首次渲染变慢。
const PAGE_SIZE = 300;

// stemOf 去掉最后一个扩展名。规则与后端 filepath.Ext 一致：
// 只有位于首字符之后的点才算扩展名分隔符。
export function stemOf(name) {
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(0, dot) : name;
}

// 事件订阅是模块级的：store 可能被重建，但底层监听必须只注册一次。
let unsubscribers = [];

// pictureOf 把封面数据转成详情里的摘要（不含 Base64）。
function pictureOf(cover) {
  return {
    mime: cover.mime,
    type: cover.type,
    size: cover.size,
    width: cover.width,
    height: cover.height,
  };
}

export const useLibraryStore = defineStore("library", {
  state: () => ({
    items: [],
    total: 0,
    token: "",
    keyword: "",
    sortBy: "fileName",
    desc: false,
    statusFilter: "",

    // listKey 只在"结果集定义变了"时自增（换关键词、换排序、重新导入）。
    // 表格据此决定是否回到顶部：改名后重新拉列表不该把用户弹回第一页。
    listKey: 0,

    // 行内重命名的草稿。放在 store 而不是组件里：
    // 虚拟滚动会销毁并在滚动回来时重建行，组件内的输入值会丢。
    renameEditing: false,
    renameDrafts: {},
    renameErrors: {},
    renameFocusId: "",

    selected: [],
    activeId: "",
    detail: null,
    detailLoading: false,
    // 方向键连按时会并发多次 GetTrack，先发后到会把详情盖成上一首。
    detailToken: 0,

    stats: { total: 0, probed: 0, dirtyCount: 0, failed: 0 },

    loading: false,
    loadingMore: false,
    importing: false,
    saving: false,
    probing: false,

    // 任务进度。同一时刻只展示一个任务，因为后端保证同类任务互斥。
    task: null,
    error: "",
    notice: null,

    // 封面与歌词按需加载：列表不携带，只有展开编辑面板时才拉取。
    // Token 用来丢弃过期响应：标签页选中即读，连续上下键会并发多次请求，
    // 先发后到的结果会把当前这首歌的封面/歌词盖成上一首的。
    //
    // coverFor / lyricsFor 记录"手上这份数据属于哪一首"。切歌时不清空旧内容
    // （清空会让封面方框先塌成占位再变回图片，连按方向键整块区域持续闪烁），
    // 改由这两个字段判断要不要重读，正确性不依赖清空动作。
    cover: null,
    coverFor: "",
    coverLoading: false,
    coverToken: 0,
    lyrics: null,
    lyricsFor: "",
    lyricsLoading: false,
    lyricsToken: 0,
  }),

  getters: {
    hasMore: (state) => state.items.length < state.total,
    isEmpty: (state) => !state.loading && state.items.length === 0,
    selectedSet: (state) => new Set(state.selected),
    isDirty: (state) => Boolean(state.detail?.track?.dirty),
    canWrite: (state) => Boolean(state.detail?.capabilities?.writable),
    activeTrack: (state) => state.items.find((item) => item.id === state.activeId) || null,
  },

  actions: {
    bindEvents() {
      if (unsubscribers.length > 0) return;
      unsubscribers.push(
        Events.On(TaskProgress, (event) => this.onProgress(event?.data ?? event)),
        Events.On(TaskDone, (event) => this.onDone(event?.data ?? event)),
        // Wails 的原生拖放事件：只把路径交给导入流程，不绕过任何检查。
        Events.On("files:dropped", (event) => {
          const payload = event?.data ?? event;
          const paths = payload?.paths ?? [];
          if (paths.length > 0) this.runImport({ paths, recursive: true });
        })
      );
    },

    unbindEvents() {
      unsubscribers.forEach((off) => off());
      unsubscribers = [];
    },

    onProgress(p) {
      if (!p) return;
      this.task = p;
      if (p.kind === "probe") this.probing = true;
    },

    onDone(d) {
      this.task = null;
      if (!d) return;
      if (d.kind === "probe") this.probing = false;
      if (d.kind === "save" || d.kind === "probe") this.refreshStats();
    },

    // buildQuery 是唯一的查询构造点，避免各调用处漏字段导致过滤条件"看起来没生效"。
    buildQuery({ offset = 0, token = "" } = {}) {
      return {
        token,
        offset,
        limit: PAGE_SIZE,
        keyword: this.keyword,
        status: this.statusFilter,
        sortBy: this.sortBy,
        desc: this.desc,
      };
    },

    async reload() {
      this.loading = true;
      this.error = "";
      try {
        // 刷新时必须丢弃旧 token，否则会复用已失效的结果集。
        const res = await LibraryService.ListTracks(this.buildQuery({ offset: 0, token: "" }));
        this.items = res?.items ?? [];
        this.total = res?.total ?? 0;
        this.token = res?.token ?? "";
        if (res?.probing) this.probing = true;

        if (this.activeId && !this.items.some((item) => item.id === this.activeId)) {
          this.activeId = "";
          this.detail = null;
        }
        this.selected = this.selected.filter((id) => this.items.some((item) => item.id === id));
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
        const res = await LibraryService.ListTracks(
          this.buildQuery({ offset: this.items.length, token: this.token })
        );
        // 翻页期间若有保存或探测改变了结果集，可能返回已存在的行，去重后再追加。
        const seen = new Set(this.items.map((item) => item.id));
        const fresh = (res?.items ?? []).filter((item) => !seen.has(item.id));
        this.items = [...this.items, ...fresh];
        this.total = res?.total ?? this.total;
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.loadingMore = false;
      }
    },

    async refreshStats() {
      try {
        this.stats = await LibraryService.GetStats();
      } catch {
        // 统计失败不影响主流程，顶栏数字保持上一次的值即可。
      }
    },

    // setKeyword 由输入框防抖后调用，每次都会重建结果集。
    async setKeyword(value) {
      if (this.keyword === value) return;
      this.keyword = value;
      this.listKey += 1;
      await this.reload();
    },

    async setSort(field) {
      if (this.sortBy === field) {
        this.desc = !this.desc;
      } else {
        this.sortBy = field;
        this.desc = false;
      }
      // 按时长/码率排序会触发后端全量补探测，这里先把状态摆出来，
      // 让用户知道"卡一下"是在算数据，而不是界面死了。
      if (["duration", "bitrate", "sampleRate"].includes(field)) {
        this.probing = true;
      }
      this.listKey += 1;
      await this.reload();
    },

    async importFolder() {
      try {
        const path = await SystemService.OpenDirectoryDialog();
        if (!path) return;
        await this.runImport({ paths: [path], recursive: true });
      } catch (err) {
        this.error = describeError(err);
      }
    },

    async importFiles() {
      try {
        const paths = await SystemService.OpenFilesDialog();
        if (!paths || paths.length === 0) return;
        await this.runImport({ paths, recursive: false });
      } catch (err) {
        this.error = describeError(err);
      }
    },

    async runImport(req) {
      this.importing = true;
      this.error = "";
      this.notice = null;
      try {
        const report = await LibraryService.ImportPaths(req);
        this.notice = {
          key: "lib.scanDone",
          params: {
            added: report?.added ?? 0,
            skipped: report?.skipped ?? 0,
            failed: report?.failed ?? 0,
          },
        };
        this.listKey += 1;
        await this.reload();
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.importing = false;
      }
    },

    toggleSelect(id) {
      const i = this.selected.indexOf(id);
      if (i >= 0) this.selected.splice(i, 1);
      else this.selected.push(id);
    },

    selectAllVisible() {
      const ids = this.items.map((item) => item.id);
      const all = ids.every((id) => this.selected.includes(id));
      this.selected = all ? [] : ids;
    },

    clearSelection() {
      this.selected = [];
    },

    async activate(id) {
      this.activeId = id;
      await this.openDetail(id);
    },

    async openDetail(id = this.activeId) {
      if (!id) {
        this.detail = null;
        return;
      }
      const token = ++this.detailToken;
      this.detailLoading = true;
      try {
        const detail = await LibraryService.GetTrack(id);
        if (token !== this.detailToken) return;
        this.detail = detail;
        this.mergeRow(detail?.track);
      } catch (err) {
        if (token !== this.detailToken) return;
        this.detail = null;
        this.error = describeError(err);
      } finally {
        if (token === this.detailToken) this.detailLoading = false;
      }
      // 统计只喂顶栏那几个数字，和编辑卡片无关。放在 loading 结束之后跑，
      // 否则切一首歌要等 GetTrack + GetStats 两次往返，卡片会一直停在"处理中"。
      if (token === this.detailToken) this.refreshStats();
    },

    // mergeRow 只更新变化的那一行，避免整页重取造成滚动位置跳动。
    mergeRow(track) {
      if (!track) return;
      const i = this.items.findIndex((item) => item.id === track.id);
      if (i >= 0) this.items[i] = { ...this.items[i], ...track };
      if (this.detail && track.id === this.activeId) {
        this.detail = { ...this.detail, track };
      }
    },

    async patchField(field, value) {
      if (!this.activeId) return;
      this.error = "";
      try {
        const res = await TagService.SetFields([this.activeId], { [field]: value });
        if (res?.skipped?.length) {
          this.error = res.skipped[0].reason;
          return;
        }
        const updated = res?.items?.[0];
        if (updated) {
          this.mergeRow(updated);
          if (this.detail) {
            this.detail = {
              ...this.detail,
              tags: { ...this.detail.tags, [field]: value },
              track: updated,
            };
          }
        }
        this.stats.dirtyCount = res?.dirtyCount ?? this.stats.dirtyCount;
      } catch (err) {
        this.error = describeError(err);
      }
    },

    async save() {
      if (!this.activeId || this.saving) return;
      this.saving = true;
      this.error = "";
      this.notice = null;
      try {
        const report = await TagService.SaveTracks([this.activeId], {
          id3Version: "",
          // 默认保留修改时间：改标签不该打乱用户按时间排序的曲库。
          keepMtime: true,
        });
        if (report?.failed > 0) {
          this.error = report.errors?.[0]?.reason || "保存失败";
        } else {
          this.notice = { key: "lib.saveDone", params: { ok: report?.ok ?? 1, failed: 0 } };
        }
        await this.openDetail(this.activeId);
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.saving = false;
      }
    },

    async discardChanges() {
      if (!this.activeId) return;
      await LibraryService.ReloadTracks([this.activeId]);
      await this.openDetail(this.activeId);
    },

    // reloadTracks 丢弃内存里的暂存值，下次访问时重新读盘。
    // 这就是右键"读取标签"的语义：会连带丢掉未保存的修改，调用方必须先确认。
    async reloadTracks(ids) {
      if (!ids || ids.length === 0) return;
      try {
        await LibraryService.ReloadTracks([...ids]);
        await this.reload();
        // 只刷新"当前正在编辑的那一条"，不替用户切换选中项。
        if (this.activeId && ids.includes(this.activeId)) await this.openDetail(this.activeId);
      } catch (err) {
        this.error = describeError(err);
      }
    },

    async removeSelected() {
      if (this.selected.length === 0) return;
      await this.removeIds([...this.selected]);
    },

    // removeIds 只把条目移出列表，磁盘文件原样保留（右键"删除项"用的就是它）。
    async removeIds(ids) {
      if (!ids || ids.length === 0) return;
      try {
        await LibraryService.RemoveTracks([...ids]);
        if (ids.includes(this.activeId)) {
          this.activeId = "";
          this.detail = null;
        }
        this.selected = this.selected.filter((id) => !ids.includes(id));
        this.listKey += 1;
        await this.reload();
      } catch (err) {
        this.error = describeError(err);
      }
    },

    // deleteFiles 会真正动磁盘：默认走回收站，只有用户明确同意才永久删除。
    // 返回的报告里 trashUnavailable 为真时，界面应追问是否改为永久删除。
    async deleteFiles(ids, permanent = false) {
      if (!ids || ids.length === 0) return null;
      this.error = "";
      try {
        const report = await LibraryService.DeleteFiles([...ids], permanent);
        if (report?.trashed || report?.deleted) {
          this.selected = this.selected.filter((id) => !ids.includes(id));
          if (ids.includes(this.activeId)) {
            this.activeId = "";
            this.detail = null;
          }
          this.listKey += 1;
          await this.reload();
        }
        if (report?.failed) {
          this.error = `${report.failed} 个文件未能删除：${report.errors?.[0]?.reason ?? ""}`;
        }
        return report;
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async revealFile(path) {
      if (!path) return;
      try {
        await SystemService.RevealInFolder(path);
      } catch (err) {
        this.error = describeError(err);
      }
    },

    async clearLibrary() {
      try {
        await LibraryService.ClearLibrary();
        this.items = [];
        this.total = 0;
        this.token = "";
        this.selected = [];
        this.activeId = "";
        this.detail = null;
        await this.refreshStats();
      } catch (err) {
        this.error = describeError(err);
      }
    },

    dismissNotice() {
      this.notice = null;
    },

    // saveOne 供右键"保存标签"使用：只写这一条，并且在没有改动时
    // 明确告诉用户"没东西可存"，而不是弹一句"成功 0 条"。
    async saveOne(id) {
      const item = this.items.find((t) => t.id === id);
      if (item && !item.dirty) {
        this.notice = { key: "lib.nothingToSave", params: {} };
        return null;
      }
      return this.saveIds([id]);
    },

    // clearTags 清空文本与编号字段后立即写盘：右键菜单是"对文件动手"的语义，
    // 暂存等用户再点保存会让人以为没生效。封面与歌词由后端保留。
    async clearTags(ids) {
      if (!ids || ids.length === 0) return null;
      this.error = "";
      try {
        const res = await TagService.ClearTags([...ids]);
        (res?.items ?? []).forEach((track) => this.mergeRow(track));
        this.stats.dirtyCount = res?.dirtyCount ?? this.stats.dirtyCount;
        if (res?.skipped?.length) {
          this.error = `${res.skipped.length} 条未能清除：${res.skipped[0].reason}`;
        }
        return await this.saveIds([...ids]);
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    dismissError() {
      this.error = "";
    },

    // ---------- M3 批量编辑与重命名 ----------

    async applyBatchPatch(patch) {
      if (this.selected.length === 0) return null;
      this.error = "";
      try {
        const res = await TagService.SetFields([...this.selected], patch);
        (res?.items ?? []).forEach((track) => this.mergeRow(track));
        if (res?.skipped?.length) {
          this.error = `${res.skipped.length} 条未能应用：${res.skipped[0].reason}`;
        }
        this.stats.dirtyCount = res?.dirtyCount ?? this.stats.dirtyCount;
        if (this.activeId) await this.openDetail(this.activeId);
        return res;
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async clearBatchFields(fields) {
      if (this.selected.length === 0) return null;
      this.error = "";
      try {
        const res = await TagService.ClearFields([...this.selected], fields);
        (res?.items ?? []).forEach((track) => this.mergeRow(track));
        this.stats.dirtyCount = res?.dirtyCount ?? this.stats.dirtyCount;
        if (this.activeId) await this.openDetail(this.activeId);
        return res;
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async previewSave(ids = this.selected) {
      try {
        return await TagService.PreviewSave([...ids]);
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    // saveIds 是唯一的批量落盘入口。返回报告由调用方决定怎么展示，
    // 但列表与统计必须在这里刷新，否则界面会显示已保存却仍有脏标记。
    async saveIds(ids = this.selected) {
      if (ids.length === 0 || this.saving) return null;
      this.saving = true;
      this.error = "";
      try {
        const report = await TagService.SaveTracks([...ids], {
          id3Version: "",
          keepMtime: true,
        });
        if (report?.failed > 0) {
          const first = report.errors?.[0];
          this.error = `${report.failed} 条保存失败：${first?.reason ?? ""}`;
        } else {
          this.notice = { key: "lib.saveDone", params: { ok: report?.ok ?? 0, failed: 0 } };
        }
        await this.reload();
        if (this.activeId) await this.openDetail(this.activeId);
        // 保存后磁盘已变，封面与歌词要重新取一次，
        // 否则面板上还挂着"未保存"的状态标记。
        if (this.activeId && this.cover) await this.loadCover(this.activeId);
        if (this.activeId && this.lyrics) await this.loadLyrics(this.activeId);
        return report;
      } catch (err) {
        this.error = describeError(err);
        return null;
      } finally {
        this.saving = false;
      }
    },

    async previewRename(req) {
      try {
        return await RenameService.PreviewRename(req);
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async applyRename(req) {
      try {
        const report = await RenameService.ApplyRename(req);
        await this.reload();
        if (this.activeId) await this.openDetail(this.activeId);
        return report;
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async previewParse(req) {
      try {
        return await RenameService.PreviewParse(req);
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async applyParse(req) {
      try {
        const res = await RenameService.ApplyParse(req);
        (res?.items ?? []).forEach((track) => this.mergeRow(track));
        if (this.activeId) await this.openDetail(this.activeId);
        return res;
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    // ---------- 行内重命名 ----------

    // beginRename 为每条曲目准备一份"当前主干名"草稿。
    // 多选时一次开多个编辑器，但每条各点各的 ✓，互不牵连。
    beginRename(ids, focusId = "") {
      const list = (ids ?? []).filter(Boolean);
      const drafts = {};
      for (const id of list) {
        const item = this.items.find((t) => t.id === id);
        if (!item) continue;
        drafts[id] = stemOf(item.fileName || item.path || "");
      }
      if (Object.keys(drafts).length === 0) return false;
      this.renameEditing = true;
      this.renameDrafts = drafts;
      this.renameErrors = {};
      this.renameFocusId = focusId || list[list.length - 1] || "";
      return true;
    },

    setRenameDraft(id, value) {
      if (!(id in this.renameDrafts)) return;
      this.renameDrafts = { ...this.renameDrafts, [id]: value };
      if (this.renameErrors[id]) {
        const next = { ...this.renameErrors };
        delete next[id];
        this.renameErrors = next;
      }
    },

    cancelRename(id = "") {
      if (!id) {
        this.renameEditing = false;
        this.renameDrafts = {};
        this.renameErrors = {};
        this.renameFocusId = "";
        return;
      }
      const drafts = { ...this.renameDrafts };
      const errors = { ...this.renameErrors };
      delete drafts[id];
      delete errors[id];
      this.renameDrafts = drafts;
      this.renameErrors = errors;
      if (Object.keys(drafts).length === 0) this.cancelRename();
    },

    // commitRename 把这一条的新名字立即写进文件名（走回收站以外的直接改名）。
    // 失败时保留编辑器并显示原因：静默关闭会让人以为改成功了。
    async commitRename(id) {
      const draft = this.renameDrafts[id];
      if (draft === undefined) return null;
      const item = this.items.find((t) => t.id === id);
      const value = String(draft).trim();

      if (value === "") {
        this.renameErrors = { ...this.renameErrors, [id]: "renameInline.empty" };
        return null;
      }
      if (item && value === stemOf(item.fileName || item.path || "")) {
        // 没改动就直接收起编辑器，不必打一次没有意义的调用。
        this.cancelRename(id);
        return null;
      }

      this.error = "";
      try {
        const report = await RenameService.RenameDirect({
          ids: [id],
          mode: "direct",
          names: { [id]: value },
          followFiles: true,
        });
        const failed =
          report?.skipped?.find((item) => item.id === id) ||
          report?.errors?.find((item) => item.id === id);
        if (failed) {
          this.renameErrors = { ...this.renameErrors, [id]: failed.reason };
          return null;
        }
        (report?.items ?? []).forEach((track) => this.mergeRow(track));
        this.cancelRename(id);
        this.notice = { key: "renameInline.done", params: { n: report?.renamed ?? 1 } };
        // 按文件名排序时，改名会改变行序；重新取一次让列表回到正确顺序。
        // 这里不动 listKey，所以表格不会把滚动位置重置到顶部。
        await this.reload();
        if (this.activeId === id) await this.openDetail(id);
        await this.refreshStats();
        return report;
      } catch (err) {
        this.renameErrors = { ...this.renameErrors, [id]: describeError(err) };
        return null;
      }
    },

    // ---------- M4 封面与歌词 ----------

    async loadCover(id = this.activeId) {
      if (!id) return;
      const token = ++this.coverToken;
      this.coverLoading = true;
      try {
        const data = await MediaService.GetCover(id);
        if (token !== this.coverToken) return;
        this.cover = data;
        this.coverFor = id;
      } catch {
        // 没有封面是常态，不该在界面上报错。
        if (token !== this.coverToken) return;
        this.cover = null;
        // 这一首确认没有封面也要记下，否则每次切页都会再读一遍文件。
        this.coverFor = id;
      } finally {
        if (token === this.coverToken) this.coverLoading = false;
      }
    },

    async pickAndSetCover(id = this.activeId) {
      if (!id) return;
      try {
        const path = await SystemService.OpenFileWithFilter("选择封面图片", "*.jpg;*.jpeg;*.png");
        if (!path) return;
        this.coverLoading = true;
        // 后端只暂存，返回的是待写入的封面；落盘统一走 saveIds。
        const res = await MediaService.SetCoverFromFile(id, path);
        this.applyStage(res, { pictures: res?.cover ? [pictureOf(res.cover)] : [] });
        if (res?.cover) this.cover = res.cover;
        this.coverFor = id;
        this.notice = { key: "media.coverStaged", params: {} };
      } catch (err) {
        this.error = describeError(err);
      } finally {
        this.coverLoading = false;
      }
    },

    async removeCover(id = this.activeId) {
      if (!id) return;
      try {
        const res = await MediaService.RemoveCover(id);
        this.applyStage(res, { pictures: [] });
        this.cover = null;
        this.coverFor = id;
        this.notice = { key: "media.coverStaged", params: {} };
      } catch (err) {
        this.error = describeError(err);
      }
    },

    async exportCover(id = this.activeId, fileName = "cover.jpg") {
      if (!id) return;
      try {
        const target = await SystemService.SaveFileDialog("导出封面", fileName, "*.jpg;*.png");
        if (!target) return;
        await MediaService.ExportCover(id, target);
        this.notice = { key: "media.coverExported", params: { path: target } };
      } catch (err) {
        this.error = describeError(err);
      }
    },

    // setCoverType 只改封面类型，不重新编码图片。
    // 传 3 是前封面，4 是后封面，其余见 coverTypes.js 的清单。
    async setCoverType(picType, id = this.activeId) {
      if (!id) return;
      try {
        const res = await MediaService.SetCoverType(id, picType);
        this.applyStage(res, { pictures: res?.cover ? [pictureOf(res.cover)] : [] });
        if (res?.cover) this.cover = res.cover;
        this.coverFor = id;
        this.notice = { key: "media.coverStaged", params: {} };
      } catch (err) {
        this.error = describeError(err);
      }
    },

    // setCoverFromPicture 把文件里的第 index 张图提升为前封面。
    async setCoverFromPicture(index, id = this.activeId) {
      if (!id) return;
      try {
        const res = await MediaService.SetCoverFromPicture(id, index);
        this.applyStage(res);
        await this.loadCover(id);
        this.notice = { key: "media.coverStaged", params: {} };
      } catch (err) {
        this.error = describeError(err);
      }
    },

    // openCover 把原图落到临时目录并用系统看图程序打开。
    async openCover(id = this.activeId) {
      if (!id) return;
      try {
        await MediaService.OpenCover(id);
      } catch (err) {
        this.error = describeError(err);
      }
    },

    async loadLyrics(id = this.activeId) {
      if (!id) return;
      const token = ++this.lyricsToken;
      this.lyricsLoading = true;
      try {
        const data = await MediaService.GetLyrics(id);
        if (token !== this.lyricsToken) return;
        this.lyrics = data;
        this.lyricsFor = id;
      } catch {
        if (token !== this.lyricsToken) return;
        this.lyrics = { text: "", timed: false, source: "" };
        // 无歌词同样是"这一首已经读过了"，记下来避免重复读盘。
        this.lyricsFor = id;
      } finally {
        if (token === this.lyricsToken) this.lyricsLoading = false;
      }
    },

    // applyStage 同步"暂存结果"：只改内存状态，磁盘还没有变化。
    // 保存按钮的可用性依赖这里写回的 track.dirty，不能漏。
    applyStage(res, { pictures } = {}) {
      if (!res?.track) return;
      this.mergeRow(res.track);
      if (this.detail && res.track.id === this.activeId) {
        this.detail = {
          ...this.detail,
          track: res.track,
          pictures: pictures ?? this.detail.pictures ?? [],
        };
      }
      this.refreshStats();
    },

    // notice 允许调用方换一条更具体的提示（例如"已导入同目录歌词 xxx"），
    // 否则同一个动作会连着弹两条 toast。
    // 传 false 表示静默：歌词页边打边暂存，每 600ms 弹一次提示比按钮还吵。
    async saveLyrics(text, id = this.activeId, notice = null) {
      if (!id) return;
      try {
        // 与封面一样只暂存，真正写盘由 saveIds 统一完成。
        const res = await MediaService.SetLyrics(id, text);
        this.applyStage(res);
        this.lyrics = res?.lyrics ?? { text, timed: /\d+:\d+/.test(text), staged: true };
        this.lyricsFor = id;
        if (notice !== false) {
          this.notice = notice ?? { key: "media.lyricsStaged", params: {} };
        }
      } catch (err) {
        this.error = describeError(err);
      }
    },

    // importLyrics 只读取并解码，不写盘：用户要先看到内容确认没有乱码。
    async importLyrics(id = this.activeId) {
      if (!id) return null;
      try {
        const path = await SystemService.OpenFileWithFilter("导入 LRC 歌词", "*.lrc;*.txt");
        if (!path) return null;
        const res = await MediaService.ImportLyricsFile(id, path);
        this.lyrics = res;
        this.lyricsFor = id;
        return res;
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    // importSiblingLyrics 自动找同目录同名 .lrc，省掉"先弹文件框再逐层翻目录"。
    // 与 importLyrics 一样只读不写：调用方拿到 text 后再决定是否暂存。
    async importSiblingLyrics(id = this.activeId) {
      if (!id) return null;
      try {
        const res = await MediaService.ImportSiblingLyrics(id);
        this.lyrics = res;
        this.lyricsFor = id;
        return res;
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async exportLyrics(encoding = "utf-8", id = this.activeId, fileName = "lyrics.lrc") {
      if (!id) return;
      try {
        const target = await SystemService.SaveFileDialog("导出歌词", fileName, "*.lrc");
        if (!target) return;
        await MediaService.ExportLyrics(id, target, encoding);
        this.notice = { key: "media.lyricsExported", params: { path: target } };
      } catch (err) {
        this.error = describeError(err);
      }
    },

    // convertTags 只改内存。预览与执行共用同一个后端方法，
    // 前端不需要自己算"哪些字段会变"，也就不会出现预览与实际不一致。
    async convertTags(ids, direction, previewOnly) {
      const list = ids && ids.length > 0 ? ids : this.activeId ? [this.activeId] : [];
      if (list.length === 0) return null;
      this.error = "";
      try {
        return await TagService.ConvertTags([...list], direction, Boolean(previewOnly));
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async cleanLyrics(text, ops) {
      try {
        return await MediaService.CleanLyrics(text, ops);
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async offsetLyrics(text, ms) {
      try {
        return await MediaService.OffsetLyrics(text, ms);
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },
  },
});
