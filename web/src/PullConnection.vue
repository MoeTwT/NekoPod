<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import ChoiceMenu from "./ChoiceMenu.vue";
import ProxyButton from "./ProxyButton.vue";
import { call, useEngine } from "./store";
defineProps<{ label?: string }>();
const value = defineModel<string>({ required: true });
const store = useEngine();
const profiles = ref<{ Name: string; Default: boolean }[]>([]);
const custom = computed(
  () =>
    !store.data?.ProxyProfiles ||
    value.value === "@" ||
    Boolean(value.value && !value.value.startsWith("@")),
);
const choices = computed(() => [
  { value: "", label: "自动匹配规则", hint: "未匹配时直连" },
  ...profiles.value.map((p) => ({
    value: "@" + p.Name,
    label: p.Name + (p.Default ? "（默认）" : ""),
  })),
  { value: "@direct", label: "仅本次直连" },
  { value: "custom", label: "临时代理" },
]);
const error = ref("");
let serial = 0;
async function refresh() {
  const n = ++serial;
  error.value = "";
  if (!store.data?.ProxyProfiles) return;
  try {
    const list = (await call({ Action: "proxy-list" })).Profiles;
    if (n === serial) profiles.value = list;
  } catch (e) {
    if (n === serial) error.value = (e as Error).message;
  }
}
const method = ref<InstanceType<typeof ChoiceMenu>>();
defineExpose({ focusMethod: () => method.value?.focus() });
onMounted(refresh);
function change(v: string) {
  if (v === "custom" && custom.value) return;
  value.value = v === "custom" ? "@" : v;
}
</script>
<template>
  <div class="connection">
    <div v-if="store.data?.ProxyProfiles" class="method">
      <div class="field">
        <span>{{ label || "拉取方式" }}</span>
        <ChoiceMenu
          ref="method"
          :model-value="custom ? 'custom' : value"
          :items="choices"
          :label="label || '拉取方式'"
          placeholder="代理不可用，请重新选择"
          @change="change"
        />
      </div>
      <ProxyButton
        @visible="
          (open) => {
            if (!open) refresh();
          }
        "
      />
    </div>
    <template v-if="custom">
      <label
        >{{ label ? "本次连接代理" : "本次拉取代理"
        }}<input
          type="password"
          :required="!!store.data?.ProxyProfiles"
          :value="value === '@' ? '' : value"
          @input="
            value =
              ($event.target as HTMLInputElement).value.trim() ||
              (store.data?.ProxyProfiles ? '@' : '')
          "
          autocomplete="off"
          placeholder="http:// 或 socks5://"
      /></label>
      <button type="button" @click="value = 'http://127.0.0.1:7890'">
        使用 NekoClash 默认地址
      </button>
    </template>
    <small v-if="error" class="error">{{ error }}</small>
  </div>
</template>
<style scoped>
.method {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 6px;
  align-items: end;
}
.connection {
  display: grid;
  gap: 6px;
  flex: 1;
  min-width: min(210px, 100%);
}
.connection label,
.field {
  min-width: 0;
  font-size: 13px;
  display: grid;
  gap: 4px;
  margin: 0;
}

.connection input {
  width: 100%;
}
</style>
