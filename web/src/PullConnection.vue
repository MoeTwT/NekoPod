<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import ProxyButton from "./ProxyButton.vue";
import { call, useEngine } from "./store";
defineProps<{ label?: string }>();
const value = defineModel<string>({ required: true });
const store = useEngine();
const profiles = ref<{ Name: string; Default: boolean }[]>([]);
const custom = ref(
  !store.data?.ProxyProfiles ||
    value.value === "@" ||
    Boolean(value.value && !value.value.startsWith("@")),
);
watch(value, (v) => {
  custom.value =
    !store.data?.ProxyProfiles || v === "@" || Boolean(v && !v.startsWith("@"));
});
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
const method = ref<HTMLSelectElement>();
defineExpose({ focusMethod: () => method.value?.focus() });
onMounted(refresh);
function change(e: Event) {
  const v = (e.target as HTMLSelectElement).value;
  custom.value = v === "custom";
  value.value = custom.value ? "@" : v;
}
</script>
<template>
  <div class="connection">
    <div v-if="store.data?.ProxyProfiles" class="method">
      <label
        >{{ label || "拉取方式" }}
        <select
          ref="method"
          :value="custom ? 'custom' : value"
          @change="change"
        >
          <option value="">自动匹配规则</option>
          <option v-for="p in profiles" :key="p.Name" :value="'@' + p.Name">
            {{ p.Name }}{{ p.Default ? "（默认）" : "" }}
          </option>
          <option
            v-if="
              value.startsWith('@') &&
              value !== '@direct' &&
              !custom &&
              !profiles.some((p) => '@' + p.Name === value)
            "
            :value="value"
            disabled
          >
            代理不可用，请重新选择
          </option>
          <option value="@direct">仅本次直连</option>
          <option value="custom">临时代理</option>
        </select> </label
      ><ProxyButton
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
    <small v-else-if="!custom && !value && store.data?.ProxyProfiles">{{
      label
        ? "按仓库和默认配置匹配。未匹配时直连。"
        : "按项目、仓库、默认配置依次匹配。未匹配时直连。"
    }}</small>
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
  min-width: 210px;
}
.connection label {
  display: grid;
  gap: 4px;
  margin: 0;
}
.connection select,
.connection input {
  width: 100%;
}
</style>
