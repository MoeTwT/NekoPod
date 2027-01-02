<script setup lang="ts">
import { computed, ref } from "vue";
import { Cable } from "@lucide/vue";
import { call, useEngine, type ProxySettings } from "./store";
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
const details = ref<HTMLDetailsElement>();
let serial = 0;
async function load() {
  if (!details.value?.open) return;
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
function choose(event: Event) {
  const key = (event.target as HTMLSelectElement).value;
  selected.value = key;
  if (!key) {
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
function changeMode(e: Event) {
  const p = value.value;
  if (!p) return;
  const transparent = (e.target as HTMLSelectElement).value === "transparent";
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
  <details ref="details" class="runtime" @toggle="load" :inert="disabled">
    <summary>
      <Cable />{{ project ? "项目运行时代理" : "运行时代理"
      }}<small>{{
        value?.Transparent ? "透明 TCP" : value ? "环境变量" : "未设置"
      }}</small>
    </summary>
    <div class="options">
      <label
        >代理方式<select :value="selected" @change="choose">
          <option value="">关闭运行时代理</option>
          <option value="custom">自定义地址</option>
          <optgroup label="复制已保存的地址" v-if="profiles.length">
            <option
              v-for="p in profiles"
              :key="p.Name"
              :value="'@' + p.Name"
              :disabled="p.Authenticated"
            >
              {{ p.Name }}{{ p.Authenticated ? "（需要认证，不可复制）" : "" }}
            </option>
          </optgroup>
        </select></label
      ><ProxyButton
        label="管理已保存的代理"
        @visible="
          (v) => {
            if (!v) load();
          }
        "
      />
    </div>
    <small v-if="error" class="error">{{ error }}</small>
    <template v-if="value">
      <label v-if="store.data?.TransparentProxy"
        >代理模式<select
          :value="value.Transparent ? 'transparent' : 'env'"
          @change="changeMode"
        >
          <option value="env">环境变量</option>
          <option value="transparent" :disabled="pod">
            透明代理 · IPv4 TCP
          </option>
        </select></label
      >
      <small v-if="pod">Pod 共享网络，仅支持环境变量。</small>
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
      <div v-if="network === 'none'" class="notice">
        当前无网络，请更换网络或关闭运行时代理。
      </div>
      <div v-else-if="local" class="notice">
        回环地址指向容器自身。请改用代理可达的 NAS 地址。<button
          v-if="gateway"
          type="button"
          @click="useGateway"
        >
          改用网关 {{ gateway }}
        </button>
      </div>
      <small v-else-if="value.Transparent"
        >使用容器可达的 IPv4 地址和端口，支持免认证 HTTP
        CONNECT、SOCKS5。上游失败不回退直连。UDP、IPv6 不经过代理。</small
      >
      <small v-else
        >支持 HTTP、HTTPS、SOCKS5 和 SOCKS5h，不含账号密码。{{
          gateway ? "当前网关 " + gateway + "。" : ""
        }}同机代理需监听容器可达的地址，并允许容器网段。</small
      >
      <label
        >{{ value.Transparent ? "直连 IPv4 地址或网段" : "绕过代理（NO_PROXY）"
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
      <small v-if="value.Transparent"
        >逗号分隔，最多 32
        项。回环和代理端口自动直连。需要直连的局域网、项目内服务请填写对应网段。容器内应用无需配置代理。</small
      >
      <small v-else
        >用逗号分隔主机、域名、IP 或
        CIDR。仅对支持代理环境变量的应用生效。代理地址对容器可见。修改已保存的代理不会自动更新容器。</small
      >
    </template>
    <small v-else>独立于镜像拉取代理。保留镜像和手动环境变量的设置。</small>
    <small v-if="project"
      >服务可用 x-nekopod-proxy 覆盖，设为 false
      可跳过注入。项目设置随草稿保存，不写入导出的 YAML。</small
    >
  </details>
</template>
<style scoped>
.runtime {
  flex-shrink: 0;
  font-size: 13px;
}
.runtime summary {
  display: list-item;
  margin: 7px 0;
}
.runtime summary svg {
  vertical-align: middle;
  margin-right: 5px;
}
.runtime summary small {
  margin-left: 8px;
}
.options {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
  align-items: end;
}
.runtime label {
  display: grid;
  gap: 5px;
  margin: 8px 0 0;
  min-width: 0;
}
.runtime input,
.runtime select {
  min-width: 0;
  width: 100%;
}
.runtime small:not(summary small) {
  display: block;
  margin: 6px 0;
  line-height: 1.5;
}
.runtime .notice {
  flex-wrap: wrap;
}
</style>
