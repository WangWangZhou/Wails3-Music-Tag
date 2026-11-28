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
    // 列设置弹窗是否打开，见 actions.openPicker。
    pickerOpen: false,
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
    //
    // minWidths 由表格按表头文字实测后传入。它是"表头能单行显示"的下界：
    // 铺满窗口时允许按比例收缩，但不会缩到把"标签格式"折成两行；
    // 当所有列都到了下界仍放不下，就不再加宽容器，让横向滚动条出现。
    grid() {
      return (containerWidth = 0, minWidths = {}) => {
        const keys = this.shown;
        const base = keys.map((key) => this.width(key));
        // 下界取两者较大值：表头文字必须放得下，同时保留六成基准宽度，
        // 否则列一多就会全部塌到表头宽度，单元格只剩省略号。
        const mins = keys.map((key, i) =>
          Math.max(40, Math.round(minWidths[key] || 0), Math.round(base[i] * 0.6))
        );
        // 用户拖出来的宽度也不能低于该列的表头宽度，否则同样会折行。
        const grown = base.map((w, i) => Math.max(w, mins[i]));
        const baseSum = grown.reduce((sum, w) => sum + w, 0);
        const toTemplate = (list) => `${CHECK_WIDTH}px ${list.map((w) => `${w}px`).join(" ")}`.trim();

        if (this.widthMode === "fixed" || !containerWidth || baseSum === 0) {
          return { template: toTemplate(grown), total: CHECK_WIDTH + baseSum };
        }

        // auto 模式按当前列宽的比例拉伸到容器宽度；
        // 存下来的仍是基准像素宽度，切回 fixed 时能回到用户设定的尺寸。
        const available = Math.max(CHECK_WIDTH, Math.round(containerWidth) - CHECK_WIDTH);
        const scale = available / baseSum;
        const scaled = grown.map((w, i) => Math.max(mins[i], Math.round(w * scale)));
        let total = scaled.reduce((sum, w) => sum + w, 0);

        if (total < available) {
          // 取整误差全部补给最后一列，避免右侧留下一条 1px 空白。
          scaled[scaled.length - 1] += available - total;
          total = available;
        } else if (total > available) {
          // 从"离最小宽度最远"的列开始收紧，先消化取整误差；
          // 所有列都到最小宽度后仍溢出，就保留溢出——这正是横向滚动条出现的条件。
          let overflow = total - available;
          const order = scaled
            .map((_, i) => i)
            .sort((a, b) => scaled[b] - mins[b] - (scaled[a] - mins[a]));
          for (const i of order) {
            if (overflow <= 0) break;
            const slack = scaled[i] - mins[i];
            if (slack <= 0) continue;
            const cut = Math.min(slack, overflow);
            scaled[i] -= cut;
            overflow -= cut;
          }
          total = scaled.reduce((sum, w) => sum + w, 0);
        }

        return { template: toTemplate(scaled), total: CHECK_WIDTH + total };
      };
    },
  },

  actions: {
    // 列设置弹窗的开关放在 store 里：工具栏不再有这个入口，
    // 现在从表头右键和设置菜单进，两个入口需要共享同一份状态。
    openPicker() {
      this.pickerOpen = true;
    },

    closePicker() {
      this.pickerOpen = false;
    },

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
    // min 是该列表头文字需要的宽度，低于它表头就会折行。
    setWidthLocal(key, width, min = 40) {
      const floor = Math.max(40, Math.round(min || 0));
      const clamped = Math.max(floor, Math.min(800, Math.round(width)));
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
