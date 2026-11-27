import { defineStore } from "pinia";
import { AppService } from "@backend/service";
import { describeError } from "@/utils/error";

// 应用级状态：版本、平台与目录信息。曲库状态将在 M1 单独建 store。
export const useAppStore = defineStore("app", {
  state: () => ({
    info: null,
    loading: false,
    error: "",
  }),
  getters: {
    version: (state) => state.info?.version ?? "-",
    platform: (state) => state.info?.platform ?? "-",
    arch: (state) => state.info?.arch ?? "-",
    paths: (state) => state.info?.paths ?? { data: "", log: "", cache: "" },
  },
  actions: {
    async loadInfo() {
      this.loading = true;
      this.error = "";
      try {
        this.info = await AppService.GetAppInfo();
        return this.info;
      } catch (err) {
        this.error = describeError(err);
        throw err;
      } finally {
        this.loading = false;
      }
    },
    // 自检用的最小调用，返回 "pong" 即代表绑定链路可用。
    async ping() {
      return AppService.Ping();
    },
  },
});
