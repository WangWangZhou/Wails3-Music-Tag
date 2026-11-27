import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import wails from "@wailsio/runtime/plugins/vite";

// 绑定目录层级很深，统一用别名收敛，业务代码不出现长路径。
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
      "@backend": fileURLToPath(
        new URL("./bindings/github.com/WangWangZhou/Wails3-Music-Tag/backend", import.meta.url),
      ),
      "@events": fileURLToPath(new URL("./bindings/events", import.meta.url)),
    },
  },
  plugins: [vue(), wails("./bindings")],
});
