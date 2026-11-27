import { defineStore } from "pinia";

// 提示只活在内存里：它是对刚刚发生的一次操作的反馈，
// 刷新后旧提示没有意义，不需要也不应该落盘。
let seq = 0;

export const useToastStore = defineStore("toast", {
  state: () => ({
    items: [],
    // 最近一条同时显示在底部状态栏，便于用户错过弹出层后回顾。
    last: null,
  }),

  actions: {
    push(message, kind = "info", ttl = 3600) {
      if (!message) return 0;
      const id = ++seq;
      this.items.push({ id, message, kind });
      // 最多叠四条，再多会盖住表格内容。
      while (this.items.length > 4) this.items.shift();
      this.last = { id, message, kind };
      setTimeout(() => this.dismiss(id), ttl);
      return id;
    },

    info(message) {
      return this.push(message, "info");
    },

    ok(message) {
      return this.push(message, "ok");
    },

    error(message) {
      return this.push(message, "error", 5600);
    },

    dismiss(id) {
      this.items = this.items.filter((item) => item.id !== id);
    },

    clear() {
      this.items = [];
      this.last = null;
    },
  },
});
