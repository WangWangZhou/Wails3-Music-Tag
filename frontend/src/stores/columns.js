import { defineStore } from "pinia";

import { useSettingsStore } from "@/stores/settings";
import {
  CHECK_WIDTH,
  COLUMN_BY_KEY,
  DEFAULT_ORDER,
  DEFAULT_VISIBLE,
  DEFAULT_WIDTHS,
} from "@/utils/columns";

// 列布局存在 settings.jsonc 里，不放 localStorage：
// 换设备、备份配置时布局才能跟着走。
export const useColumnsStore = defineStore("columns", {
  state: () => ({
    order: [...DEFAULT_ORDER],
    visible: [...DEFAULT_VISIBLE],
    widths: { ...DEFAULT_WIDTHS },
    widthMode: "auto",
  }),

  getters: {
    // shown 保持"全部列顺序"里的相对位置，隐藏再显示不会跑到末尾。
    shown(state) {
      return state.order.filter((key) => state.visible.includes(key) && COLUMN_BY_KEY[key]);
    },
    all(state) {
      return state.order.filter((key) => COLUMN_BY_KEY[key]);
    },
    width: (state) => (key) => {
      const w = state.widths[key];
      return Number.isFinite(w) && w >= 40 && w <= 800 ? w : DEFAULT_WIDTHS[key] || 120;
    },
    // 返回一份布局描述：表头与行必须共用同一份，否则虚拟滚动时列会错位。
    grid() {
      return (containerWidth = 0) => {
        const base = this.shown.map((key) => this.width(key));
        const baseSum = base.reduce((sum, w) => sum + w, 0);
        if (this.widthMode === "fixed" || !containerWidth || baseSum === 0) {
          const parts = base.map((w) => `${w}px`);
          return {
            template: `${CHECK_WIDTH}px ${parts.join(" ")}`.trim(),
            total: CHECK_WIDTH + baseSum,
          };
        }

        // auto 模式按当前列宽的比例拉伸到容器宽度；
        // 存下来的仍是基准像素宽度，切回 fixed 时能回到用户设定的尺寸。
        const available = Math.max(CHECK_WIDTH, Math.round(containerWidth) - CHECK_WIDTH);
        const scale = available / baseSum;
        const scaled = base.map((w) => Math.max(40, Math.round(w * scale)));
        let total = CHECK_WIDTH + scaled.reduce((sum, w) => sum + w, 0);
        const target = CHECK_WIDTH + available;
        if (scaled.length > 0 && total !== target) {
          const last = scaled.length - 1;
          scaled[last] = Math.max(40, scaled[last] + (target - total));
          total = CHECK_WIDTH + scaled.reduce((sum, w) => sum + w, 0);
        }
        const parts = scaled.map((w) => `${w}px`);
        return { template: `${CHECK_WIDTH}px ${parts.join(" ")}`.trim(), total };
      };
    },
    gridTemplate() {
      return (containerWidth = 0) => this.grid(containerWidth).template;
    },
    gridWidth() {
      return (containerWidth = 0) => this.grid(containerWidth).total;
    },
  },

  actions: {
    syncFromSettings() {
      const settings = useSettingsStore();
      const ui = settings.value?.ui || {};
      const validOrder = (ui.columnOrder || []).filter((key) => COLUMN_BY_KEY[key]);
      this.order = validOrder.length > 0 ? dedupe([...validOrder, ...DEFAULT_ORDER]) : [...DEFAULT_ORDER];
      const validVisible = (ui.visibleColumns || []).filter((key) => COLUMN_BY_KEY[key]);
      this.visible = validVisible.length > 0 ? dedupe(validVisible) : [...DEFAULT_VISIBLE];
      this.widths = { ...DEFAULT_WIDTHS, ...(ui.columnWidths || {}) };
      this.widthMode = ui.columnWidthMode === "fixed" ? "fixed" : "auto";
    },

    async setWidthMode(mode) {
      const next = mode === "fixed" ? "fixed" : "auto";
      this.widthMode = next;
      const settings = useSettingsStore();
      return settings.update({ ui: { columnWidthMode: next } });
    },

    // 拖拽过程中只改内存：每帧写 settings.jsonc 会让界面掉帧。
    setWidthLocal(key, width) {
      const clamped = Math.max(40, Math.min(800, Math.round(width)));
      this.widths[key] = clamped;
    },

    async persistWidths() {
      const settings = useSettingsStore();
      return settings.update({ ui: { columnWidths: { ...this.widths } } });
    },

    async toggleVisible(key, on) {
      const next = new Set(this.visible);
      if (on) next.add(key);
      else next.delete(key);
      this.visible = [...next];
      const settings = useSettingsStore();
      return settings.update({ ui: { visibleColumns: this.visible } });
    },

    async move(key, delta) {
      const index = this.order.indexOf(key);
      const target = index + delta;
      if (index < 0 || target < 0 || target >= this.order.length) return;
      const next = [...this.order];
      [next[index], next[target]] = [next[target], next[index]];
      this.order = next;
      const settings = useSettingsStore();
      return settings.update({ ui: { columnOrder: next } });
    },

    async reset() {
      this.order = [...DEFAULT_ORDER];
      this.visible = [...DEFAULT_VISIBLE];
      this.widths = { ...DEFAULT_WIDTHS };
      this.widthMode = "auto";
      const settings = useSettingsStore();
      return settings.update({
        ui: {
          columnOrder: this.order,
          visibleColumns: this.visible,
          columnWidths: this.widths,
          columnWidthMode: this.widthMode,
        },
      });
    },
  },
});

function dedupe(list) {
  return [...new Set(list)];
}
