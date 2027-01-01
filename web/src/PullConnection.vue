<script setup lang="ts">
import { onMounted, ref } from "vue";
import { call, useEngine } from "./store";
const value = defineModel<string>({ required: true });
const store = useEngine();
const profiles = ref<{ Name: string; Default: boolean }[]>([]);
const custom = ref(
  !store.data?.ProxyProfiles ||
    Boolean(value.value && !value.value.startsWith("@")),
);
const error = ref("");
onMounted(async () => {
  if (!store.data?.ProxyProfiles) return;
  try {
    profiles.value = (await call({ Action: "proxy-list" })).Profiles;
  } catch (e) {
    error.value = (e as Error).message;
  }
});
function change(e: Event) {
  const v = (e.target as HTMLSelectElement).value;
  custom.value = v === "custom";
  value.value = custom.value ? "@" : v;
}
</script>
<template>
  <div class="connection">
    <label v-if="store.data?.ProxyProfiles"
      >拉取方式
      <select :value="custom ? 'custom' : value" @change="change">
        <option value="">自动匹配规则</option>
        <option v-for="p in profiles" :key="p.Name" :value="'@' + p.Name">
          {{ p.Name }}{{ p.Default ? "（默认）" : "" }}
        </option>
        <option value="@direct">仅本次直连</option>
        <option value="custom">临时代理</option>
      </select>
    </label>
    <template v-if="custom">
      <label
        >本次拉取代理<input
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
    <small v-else-if="!custom && !value && store.data?.ProxyProfiles"
      >按项目、仓库、默认配置依次匹配。未匹配时直连。</small
    >
  </div>
</template>
<style scoped>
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
