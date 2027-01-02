<script setup lang="ts">
import { computed, ref } from "vue";
import { Cable } from "@lucide/vue";
import { call, useEngine, type ProxySettings } from "./store";
import SettingsPanel from "./SettingsPanel.vue";
import ChoiceMenu from "./ChoiceMenu.vue";
import ProxyButton from "./ProxyButton.vue";

type Profile = { Name: string; Endpoint: string; Authenticated: boolean };
const props = defineProps<{
  network?: string;
  pod?: boolean;
  project?: boolean;
  disabled?: boolean;
}>();
const value = defineModel<ProxySettings>();
const store = useEngine();
const profiles = ref<Profile[]>([]);
const error = ref("");
const selected = ref(value.value ? "custom" : "");
const gateway = computed(
  () =>
    store.data?.Networks?.find((n) => n.Name === props.network)?.Subnets?.[0]
      ?.Gateway,
);
const saved = computed(() =>
  profiles.value.map((p) => ({
    value: "@" + p.Name,
    label: p.Name,
    hint: p.Authenticated ? "需要认证，无法用于运行时代理" : p.Endpoint,
    disabled: p.Authenticated,
  })),
);
const isSaved = computed(() => selected.value.startsWith("@"));
const expanded = ref(false);
function toggle(event: Event) {
  expanded.value = (event.currentTarget as HTMLDetailsElement).open;
  if (expanded.value) load();
}
let serial = 0;
async function load() {
  if (!expanded.value) return;
  const request = ++serial;
  try {
    const result = await call({ Action: "proxy-list" });
    if (request !== serial) return;
    profiles.value = result.Profiles;
    error.value = "";
    if (
      selected.value.startsWith("@") &&
      !profiles.value.some(
        (p) =>
          !p.Authenticated &&
          "@" + p.Name === selected.value &&
          p.Endpoint === value.value?.Endpoint,
      )
    )
      selected.value = "custom";
  } catch (e) {
    if (request === serial) error.value = (e as Error).message;
  }
}
function choose(key: string) {
  selected.value = key;
  if (!key) {
    previousBypass.value = undefined;
    value.value = undefined;
    return;
  }
  const profile = profiles.value.find(
    (p) => "@" + p.Name === key && !p.Authenticated,
  );
  value.value = {
    Transparent: value.value?.Transparent,
    Endpoint: profile?.Endpoint ?? value.value?.Endpoint ?? "",
    NoProxy: value.value?.NoProxy ?? "localhost,127.0.0.1,::1",
  };
}
const previousBypass = ref<string>();
function changeMode(transparent: boolean) {
  const p = value.value;
  if (!p || !!p.Transparent === transparent) return;
  if (transparent) {
    previousBypass.value = p.NoProxy;
    if (p.NoProxy === "localhost,127.0.0.1,::1") p.NoProxy = "";
  } else if (!p.NoProxy && previousBypass.value)
    p.NoProxy = previousBypass.value;
  p.Transparent = transparent;
}
const local = computed(() =>
  /^[a-z0-9]+:\/\/(?:localhost|127(?:\.\d+){3}|0\.0\.0\.0|\[::1?\]):/i.test(
    value.value?.Endpoint || "",
  ),
);
function useGateway() {
  if (!value.value || !gateway.value) return;
  const addr = gateway.value.includes(":")
    ? "[" + gateway.value + "]"
    : gateway.value;
  value.value.Endpoint = value.value.Endpoint.replace(
    /(\/\/).*(:\d+)$/,
    (_, prefix, port) => prefix + addr + port,
  );
  selected.value = "custom";
}
</script>
<template>
  <SettingsPanel
    class="runtime"
    :label="project ? '项目运行时代理' : '运行时代理'"
    :status="value?.Transparent ? '透明 TCP' : value ? '环境变量' : '已关闭'"
    :active="!!value"
    @toggle="toggle"
    :inert="disabled"
  >
    <template #icon><Cable /></template>
    <div class="options">
      <div class="segments" role="group" aria-label="代理方式">
        <button type="button" :aria-pressed="!selected" @click="choose('')">
          关闭
        </button>
        <button
          type="button"
          :aria-pressed="selected === 'custom'"
          @click="choose('custom')"
        >
          自定义地址
        </button>
        <ChoiceMenu
          class="saved"
          :class="{ active: isSaved }"
          :model-value="isSaved ? selected : undefined"
          @update:model-value="(v) => v && choose(v)"
          :items="saved"
          label="复制已保存的地址"
          placeholder="已保存"
          :disabled="!saved.length"
        />
      </div>
      <div
        v-if="value && store.data?.TransparentProxy"
        class="segments"
        role="group"
        aria-label="代理模式"
      >
        <button
          type="button"
          :aria-pressed="!value.Transparent"
          @click="changeMode(false)"
        >
          环境变量
        </button>
        <button
          type="button"
          :aria-pressed="!!value.Transparent"
          :disabled="pod"
          @click="changeMode(true)"
        >
          透明代理
        </button>
      </div>
      <div class="manage">
        <ProxyButton
          label="管理已保存的代理"
          @visible="
            (v) => {
              if (!v) load();
            }
          "
        />
      </div>
    </div>
    <small v-if="error" class="error">{{ error }}</small>
    <template v-if="value">
      <div class="fields">
        <label
          >运行时代理地址<input
            required
            :value="value.Endpoint"
            @input="
              value.Endpoint = ($event.target as HTMLInputElement).value.trim();
              selected = 'custom';
            "
            :placeholder="
              value.Transparent
                ? 'http://192.0.2.1:7890'
                : 'http://proxy.example.org:7890'
            "
            maxlength="512"
            spellcheck="false"
            autocomplete="off"
        /></label>
        <label
          >{{
            value.Transparent
              ? "直连 IPv4 或网段（逗号分隔，最多 32 项）"
              : "绕过代理（NO_PROXY）"
          }}<input
            v-model.trim="value.NoProxy"
            maxlength="1024"
            :placeholder="
              value.Transparent
                ? '例如 192.0.2.0/24'
                : 'localhost,127.0.0.1,::1,db,.example.org'
            "
            spellcheck="false"
            autocomplete="off"
        /></label>
      </div>
      <div v-if="network === 'none'" class="notice">
        当前无网络，请更换网络或关闭运行时代理。
      </div>
      <div v-else-if="local" class="notice">
        回环地址指向容器自身。请改用容器可达的 NAS 地址。<button
          v-if="gateway"
          type="button"
          @click="useGateway"
        >
          改用网关 {{ gateway }}
        </button>
      </div>
      <small v-if="pod">Pod 成员共享网络，仅支持环境变量。</small>
      <small v-if="value.Transparent"
        >仅代理 IPv4 TCP，限免认证 HTTP CONNECT 或 SOCKS5。代理故障时阻断，UDP
        和 IPv6 直连。</small
      >
      <small v-else
        >应用需支持代理变量。地址对容器可见，请勿填写凭据。直连目标用逗号分隔。{{
          gateway ? "当前网关 " + gateway + "。" : ""
        }}</small
      >
      <small v-if="isSaved"
        >已复制该地址。原配置的后续修改不会同步到容器。</small
      >
      <small v-if="project">导出的 YAML 不含项目代理。</small>
    </template>
  </SettingsPanel>
</template>
<style scoped>
.options {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.options .manage {
  margin-left: auto;
}
.segments {
  display: flex;
  align-items: center;
  min-width: 0;
  max-width: 100%;
  padding: 3px;
  gap: 2px;
  border-radius: 8px;
  background: var(--nav);
  border: 1px solid var(--line);
}
.segments > button,
.saved :deep(.trigger) {
  height: 28px;
  min-height: 28px;
  font-size: 13px;
  line-height: 1.2;
  color: var(--muted);
  background: transparent;
  border: 0;
  padding: 4px 10px;
  border-radius: 5px;
}
.segments > button {
  transition: none;
  flex: none;
}
.segments > button:where(:hover:not(:disabled):not([aria-pressed="true"])),
.saved:not(.active) :deep(.trigger:hover:not(:disabled)) {
  color: var(--fg);
  background: var(--surface-hover, var(--bg));
}
.segments > button[aria-pressed="true"],
.saved.active :deep(.trigger) {
  color: var(--blue);
  background: var(--tint);
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--blue) 32%, transparent);
  font-weight: 600;
}
.segments .saved {
  width: auto;
  max-width: 154px;
  min-width: 68px;
}
.fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(220px, 100%), 1fr));
  gap: 10px;
  margin: 10px 0 0;
}
.fields label {
  display: grid;
  gap: 4px;
  min-width: 0;
  margin: 0;
}
.fields input {
  min-width: 0;
  width: 100%;
  font-size: 13px;
}
.runtime small {
  display: block;
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.5;
}
.runtime .notice {
  flex-wrap: wrap;
  margin-top: 8px;
}
</style>
