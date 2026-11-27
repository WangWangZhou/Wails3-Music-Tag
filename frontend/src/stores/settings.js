import { defineStore } from "pinia";
import { Events } from "@wailsio/runtime";
import { SettingsService } from "@backend/service";
import { SettingsChanged } from "@events";

import { setLocale } from "@/locales";
import { describeError } from "@/utils/error";

// 事件订阅是模块级的：store 可能被重建，监听必须只注册一次。
let unsubscribers = [];

// 跟随系统主题用的媒体查询。只在支持的环境创建，方便在测试/旧内核下降级。
const media = typeof window !== "undefined" && window.matchMedia
  ? window.matchMedia("(prefers-color-scheme: dark)")
  : null;

export const useSettingsStore = defineStore("settings", {
  state: () => ({
    value: null,
    loading: false,
    error: "",
    systemDark: media?.matches ?? false,
  }),

  getters: {
    ready: (state) => Boolean(state.value),
    ui: (state) => state.value?.ui ?? {},
    providers: (state) => state.value?.providers ?? {},
    write: (state) => state.value?.write ?? {},
    cover: (state) => state.value?.cover ?? {},
    themeSetting: (state) => state.value?.ui?.theme ?? "system",
    // 主题三态里的 system 需要在这里解析成实际值，
    // 否则组件拿到 "system" 无法决定用哪套变量。
    resolvedTheme: (state) => {
      const theme = state.value?.ui?.theme ?? "system";
      if (theme === "system") return state.systemDark ? "dark" : "light";
      return theme;
    },
  },

  actions: {
    bindEvents() {
      if (unsubscribers.length > 0) return;
      unsubscribers.push(
        Events.On(SettingsChanged, (event) => this.apply(event?.data ?? event))
      );
      // 系统主题变化要即时跟随；不重新拉设置，只重算实际主题。
      media?.addEventListener?.("change", (event) => {
        this.systemDark = event.matches;
        this.applyTheme();
      });
    },

    unbindEvents() {
      unsubscribers.forEach((off) => off());
      unsubscribers = [];
    },

    async load() {
      this.loading = true;
      this.error = "";
      try {
        const next = await SettingsService.GetSettings();
        this.apply(next);
        return next;
      } catch (err) {
        this.error = describeError(err);
        return null;
      } finally {
        this.loading = false;
      }
    },

    // apply 统一处理"后端返回全量设置"的场景：以后端值为准覆盖本地状态，
    // 避免前后端各存一份、增量合并出错。
    apply(next) {
      if (!next) return;
      this.value = next;
      // 空串表示跟随系统语言，此时保持启动时探测到的语言，不强行改写。
      if (next.ui?.locale) setLocale(next.ui.locale);
      this.applyTheme();
    },

    applyTheme() {
      document.documentElement.dataset.theme = this.resolvedTheme;
    },

    async update(patch) {
      this.error = "";
      try {
        const next = await SettingsService.UpdateSettings(patch);
        this.apply(next);
        return next;
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    async reset(group = "") {
      this.error = "";
      try {
        const next = await SettingsService.ResetSettings(group);
        this.apply(next);
        return next;
      } catch (err) {
        this.error = describeError(err);
        return null;
      }
    },

    setLocale(code) {
      return this.update({ ui: { locale: code } });
    },

    setTheme(theme) {
      return this.update({ ui: { theme } });
    },

    setNetworkEnabled(enabled) {
      return this.update({ providers: { allowNetwork: Boolean(enabled) } });
    },

    setProviderEnabled(id, enabled) {
      return this.update({ providers: { enabled: { [id]: Boolean(enabled) } } });
    },

    setLastFMKey(key) {
      return this.update({ providers: { lastfmApiKey: String(key ?? "") } });
    },

    setProviderOrder(order) {
      return this.update({ providers: { order } });
    },

    // 能力开关与"源是否勾选"是两件事：前者决定用这个源做什么，
    // 后者决定用不用这个源。只有两者同时为真才会真正联网。
    setProviderCapability(id, cap, enabled) {
      return this.update({ providers: { capabilities: { [id]: { [cap]: Boolean(enabled) } } } });
    },

    setSearchLimit(limit) {
      return this.update({ providers: { searchLimit: limit } });
    },
  },
});
