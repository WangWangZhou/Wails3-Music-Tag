import { createRouter, createWebHashHistory } from "vue-router";

import AboutView from "@/views/AboutView.vue";
import HistoryView from "@/views/HistoryView.vue";
import LibraryView from "@/views/LibraryView.vue";
import MatchQueueView from "@/views/MatchQueueView.vue";
import SettingsView from "@/views/SettingsView.vue";

// 用 hash 模式而不是 history 模式：Wails 的资源处理器按文件路径分发，
// 前端路由若是 /settings 这样的真实路径，刷新时会 404。
// hash 永远只请求 index.html，桌面端与 Android WebView 都一致。
const routes = [
  { path: "/", redirect: "/library" },
  { path: "/library", name: "library", component: LibraryView },
  { path: "/match", name: "match", component: MatchQueueView },
  { path: "/history", name: "history", component: HistoryView },
  { path: "/settings", name: "settings", component: SettingsView },
  { path: "/about", name: "about", component: AboutView },
  { path: "/:pathMatch(.*)*", redirect: "/library" },
];

const router = createRouter({
  history: createWebHashHistory(),
  routes,
});

export default router;
