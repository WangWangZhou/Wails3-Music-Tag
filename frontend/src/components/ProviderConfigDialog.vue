<script setup>
import { reactive, watch } from "vue";
import { useI18n } from "vue-i18n";

const props = defineProps({
  open: { type: Boolean, default: false },
  provider: { type: Object, default: null },
});

const emit = defineEmits(["close", "save"]);
const { t } = useI18n();
const form = reactive({});

// 每次打开都清空输入：上次填过的 Key 不应残留到另一个源上。
watch(
  () => props.open,
  (open) => {
    if (!open) return;
    for (const key of Object.keys(form)) delete form[key];
    for (const field of props.provider?.configFields ?? []) form[field.key] = "";
  }
);

function save() {
  emit("save", { ...form });
}
</script>

<template>
  <div v-if="open && provider" class="overlay" @click.self="emit('close')">
    <div class="dialog">
      <header class="head">
        <div>
          <h2 class="title">{{ t("settings.providerSettings") }}</h2>
          <p class="sub">{{ provider.name }}</p>
        </div>
        <button class="close" :title="t('lib.cancel')" @click="emit('close')">×</button>
      </header>

      <p class="hint">{{ t("settings.providerSettingsHint") }}</p>

      <div class="body">
        <label v-for="field in provider.configFields || []" :key="field.key" class="field">
          <span class="label">
            {{ t(field.labelKey) }}
            <em v-if="field.configured" class="configured">{{ t("settings.keyPresent") }}</em>
          </span>
          <input
            v-model="form[field.key]"
            class="input"
            :type="field.secret ? 'password' : 'text'"
            autocomplete="off"
            :placeholder="t(field.placeholderKey)"
          />
        </label>
        <p v-if="!(provider.configFields || []).length" class="empty">
          {{ t("settings.providerSettingsHint") }}
        </p>
      </div>

      <footer class="foot">
        <button class="button" @click="emit('close')">{{ t("lib.cancel") }}</button>
        <button class="button button-primary" @click="save">{{ t("settings.save") }}</button>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  z-index: 60;
  display: grid;
  place-items: center;
  background: rgba(0, 0, 0, 0.35);
}

.dialog {
  width: 420px;
  max-width: calc(100vw - 40px);
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.25);
}

.head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: 14px 16px;
  border-bottom: 1px solid var(--border);
}

.title {
  margin: 0;
  font-size: 14px;
}

.sub {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--text-2);
}

.close {
  border: 0;
  background: transparent;
  color: var(--text-3);
  font-size: 20px;
  line-height: 1;
  cursor: pointer;
}

.hint {
  margin: 0;
  padding: 12px 16px 0;
  font-size: 11px;
  color: var(--text-3);
  line-height: 1.6;
}

.body {
  padding: 12px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.label {
  font-size: 12px;
  color: var(--text-2);
}

.configured {
  margin-left: 6px;
  font-style: normal;
  font-size: 11px;
  color: var(--ok);
}

.input {
  width: 100%;
  padding: 7px 9px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
  font-family: inherit;
}

.input:focus {
  outline: none;
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.empty {
  margin: 0;
  font-size: 12px;
  color: var(--text-3);
}

.foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 10px 16px;
  border-top: 1px solid var(--border);
}

.button {
  padding: 6px 14px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  cursor: pointer;
}

.button-primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}
</style>
