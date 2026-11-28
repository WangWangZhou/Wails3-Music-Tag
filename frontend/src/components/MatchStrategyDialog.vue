<script setup>
import { computed, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { SettingsService } from "@backend/service";
import { MATCH_FIELDS } from "@/stores/match";

const props = defineProps({
  open: { type: Boolean, default: false },
});
const emit = defineEmits(["close"]);

const { t } = useI18n();

// 封面与歌词也在策略里：整体应用时是否顺带写它们由这两个开关决定。
const FIELDS = ["cover", "lyrics", ...MATCH_FIELDS];

const draft = reactive({ fields: {}, threads: 4, skipInstrumental: true });
const busy = ref(false);
const error = ref("");

const rows = computed(() =>
  FIELDS.map((key) => ({
    key,
    label:
      key === "cover"
        ? t("lib.cover")
        : key === "lyrics"
          ? t("lyrics.title")
          : t(`field.${key}`),
  }))
);

// 每次打开都重新读设置：面板可能在另一个窗口里被改过，
// 用上次的副本展示会让用户以为改动没保存。
watch(
  () => props.open,
  async (open) => {
    if (!open) return;
    error.value = "";
    draft.fields = {};
    // 兜底值与后端 DefaultMatchFields 保持一致：只勾封面与歌词。
    // 正常情况下 saved 里 15 项齐全，这里只在配置缺项时生效。
    for (const key of FIELDS) {
      const on = key === "cover" || key === "lyrics";
      draft.fields[key] = { enabled: on, overwrite: on };
    }
    try {
      const settings = await SettingsService.GetSettings();
      const saved = settings?.match?.fields ?? {};
      for (const key of FIELDS) {
        const rule = saved[key];
        if (rule) {
          draft.fields[key] = { enabled: !!rule.enabled, overwrite: !!rule.overwrite };
        }
      }
      draft.skipInstrumental = settings?.match?.skipInstrumental !== false;
      draft.threads = settings?.providers?.concurrency ?? 4;
    } catch (err) {
      error.value = String(err?.message || err);
    }
  }
);

async function save() {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    // 线程数落在 providers.concurrency 上：批量匹配直接读它，
    // 不再单独存一份，面板与后端只有一处真源。
    await SettingsService.UpdateSettings({
      match: { fields: { ...draft.fields }, skipInstrumental: draft.skipInstrumental },
      providers: { concurrency: draft.threads },
    });
    emit("close");
  } catch (err) {
    error.value = String(err?.message || err);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div v-if="open" class="overlay" @click.self="emit('close')">
    <section class="dialog">
      <header class="head">
        <div>
          <h2 class="title">{{ t("match.strategyTitle") }}</h2>
          <p class="sub">{{ t("match.strategyHint") }}</p>
        </div>
        <button class="close" :title="t('lib.cancel')" @click="emit('close')">×</button>
      </header>

      <p v-if="error" class="banner" @click="error = ''">{{ error }}</p>

      <div class="table">
        <div class="trow thead">
          <span class="name">{{ t("match.item") }}</span>
          <span>{{ t("match.enabled") }}</span>
          <span>{{ t("match.overwriteCol") }}</span>
        </div>
        <label v-for="row in rows" :key="row.key" class="trow">
          <span class="name">{{ row.label }}</span>
          <input v-model="draft.fields[row.key].enabled" type="checkbox" />
          <input
            v-model="draft.fields[row.key].overwrite"
            type="checkbox"
            :disabled="!draft.fields[row.key].enabled"
          />
        </label>
      </div>

      <div class="extra">
        <label class="threads">
          <span>{{ t("match.threads") }}</span>
          <input v-model.number="draft.threads" type="range" min="1" max="8" step="1" />
          <span class="mono">{{ draft.threads }}</span>
        </label>
        <label class="check">
          <input v-model="draft.skipInstrumental" type="checkbox" />
          <span>{{ t("match.skipInstrumental") }}</span>
        </label>
      </div>

      <footer class="foot">
        <button class="button" @click="emit('close')">{{ t("lib.cancel") }}</button>
        <button class="button button-primary" :disabled="busy" @click="save">
          {{ t("settings.save") }}
        </button>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  z-index: 60;
  display: grid;
  place-items: center;
  background: rgba(16, 20, 28, 0.42);
  padding: 24px;
}

.dialog {
  width: 480px;
  max-width: 100%;
  max-height: 88vh;
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  box-shadow: 0 24px 60px rgba(16, 20, 28, 0.28);
  overflow: hidden;
}

.head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 16px 10px;
}

.title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
}

.sub {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--text-3);
}

.close {
  border: 0;
  background: transparent;
  color: var(--text-3);
  font-size: 18px;
  cursor: pointer;
}

.banner {
  margin: 0 16px 8px;
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  background: rgba(192, 57, 43, 0.1);
  color: var(--danger, #c0392b);
  font-size: 12px;
  cursor: pointer;
}

.table {
  overflow: auto;
  padding: 0 16px;
  border-top: 1px solid var(--border-subtle, var(--border));
  border-bottom: 1px solid var(--border-subtle, var(--border));
}

.trow {
  display: grid;
  grid-template-columns: 1fr 64px 64px;
  align-items: center;
  gap: 8px;
  padding: 5px 0;
  font-size: 12px;
  border-bottom: 1px solid var(--border-subtle, var(--border));
  cursor: pointer;
}

.trow:last-child {
  border-bottom: 0;
}

.trow.thead {
  position: sticky;
  top: 0;
  background: var(--surface);
  color: var(--text-3);
  font-size: 11px;
  cursor: default;
}

.trow input {
  justify-self: center;
}

.name {
  color: var(--text-2);
}

.extra {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 16px;
}

.threads {
  display: grid;
  grid-template-columns: auto 1fr auto;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--text-2);
}

.check {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-2);
}

.mono {
  font-family: "Cascadia Mono", "Consolas", monospace;
  color: var(--text);
}

.foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 10px 16px 14px;
}

.button {
  padding: 6px 12px;
  border: 1px solid var(--border-strong, var(--border));
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
  cursor: pointer;
}

.button-primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}

.button:disabled {
  opacity: 0.5;
  cursor: default;
}
</style>
