<script setup lang="ts">
import ChoiceMenu from "./ChoiceMenu.vue";
import { computed, onMounted, ref, nextTick } from "vue";
import {
  Plus,
  Cable,
  Pencil,
  Trash2,
  RefreshCw,
  LockKeyhole,
  X,
  Network,
} from "@lucide/vue";
import { call, useEngine } from "./store";
type Profile = {
  Name: string;
  Endpoint: string;
  Backup: string;
  Timeout: number;
  Default: boolean;
  Authenticated: boolean;
  Projects: string[];
  Registries: string[];
  Bypass: string[];
};
type View = { Revision: string; Profiles: Profile[] };
const emit = defineEmits<{ editing: [value: boolean] }>();
const store = useEngine();
const blank = (): Profile => ({
  Name: "",
  Endpoint: "",
  Backup: "",
  Timeout: 35,
  Default: false,
  Authenticated: false,
  Projects: [],
  Registries: [],
  Bypass: [],
});
const editor = ref<HTMLFormElement>();
const data = ref<View>(),
  p = ref(blank()),
  dialog = ref(""),
  error = ref(""),
  message = ref(""),
  busy = ref(false),
  testing = ref(""),
  username = ref(""),
  password = ref(""),
  forget = ref(false),
  confirm = ref("");
const backups = computed(() => [
  { value: "", label: "不使用，失败时停止" },
  ...(data.value?.Profiles ?? [])
    .filter((x) => x.Name !== p.value.Name)
    .map((x) => ({ value: x.Name, label: x.Name })),
]);
const keys = ["Projects", "Registries", "Bypass"] as const;
const fields = {
  Projects: ["匹配项目", "例如 media, home"],
  Registries: ["匹配仓库", "例如 docker.io, ghcr.io"],
  Bypass: ["绕过此代理的仓库", "例如 registry.example.org:5000"],
};
const rules = ref({ Projects: "", Registries: "", Bypass: "" });
async function request(action: string, extra: object = {}) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  message.value = "";
  try {
    const r = await call({
      Action: "proxy-" + action,
      Revision: data.value?.Revision || "",
      ...extra,
    });
    if (action === "test") message.value = testing.value + " · " + r;
    else {
      data.value = r;
      close();
      if (action !== "list")
        message.value = action === "save" ? "配置已保存" : "代理已删除";
    }
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
    testing.value = "";
  }
}
function refresh() {
  if (store.data?.ProxyProfiles) request("list");
}
onMounted(refresh);
function open(action: string, item?: Profile) {
  p.value = item ? { ...item } : blank();
  for (const key of keys) rules.value[key] = (p.value[key] || []).join(", ");
  dialog.value = action;
  error.value = "";
  message.value = "";
  emit("editing", true);
  nextTick(() =>
    editor.value
      ?.querySelector<HTMLInputElement>("input:not(:disabled)")
      ?.focus(),
  );
}
function close() {
  dialog.value = "";
  p.value = blank();
  username.value = "";
  password.value = "";
  forget.value = false;
  confirm.value = "";
  error.value = "";
  emit("editing", false);
}
function preset() {
  if (dialog.value === "new" && !p.value.Name) p.value.Name = "NekoClash";
  p.value.Endpoint = "http://127.0.0.1:7890";
}
function submit() {
  if (dialog.value === "delete") {
    request("delete", { Target: p.value.Name, Confirm: confirm.value });
    return;
  }
  for (const key of keys)
    p.value[key] = rules.value[key].split(/[,，\s]+/).filter(Boolean);
  request("save", {
    Change: {
      Profile: p.value,
      Create: dialog.value === "new",
      Forget: forget.value,
      Username: forget.value ? "" : username.value,
      Password: forget.value ? "" : password.value,
    },
  });
}
</script>
<template>
  <div v-if="!store.data?.ProxyProfiles && !dialog" class="notice">
    请先更新 NekoPod 本机管理服务以使用代理配置。
  </div>
  <section v-else class="proxies">
    <div class="tools">
      <h2>代理配置</h2>
      <span class="grow" /><button
        :disabled="busy"
        title="重新读取配置"
        @click="refresh"
      >
        <RefreshCw /></button
      ><button class="primary" :disabled="busy || !data" @click="open('new')">
        <Plus />添加代理</button
      ><slot />
    </div>
    <p v-if="message" class="result" role="status">{{ message }}</p>
    <p v-if="error && !dialog" class="error" role="alert">{{ error }}</p>
    <div class="empty" v-if="data && !data.Profiles.length">
      <Network />
      <h2>尚未配置代理</h2>
      <span>可为不同项目和镜像仓库指定代理。</span>
    </div>
    <div v-for="item in data?.Profiles" :key="item.Name" class="profile">
      <div class="row">
        <span class="network-icon"><Network /></span
        ><strong>{{ item.Name }}</strong
        ><span v-if="item.Default" class="status running">默认</span
        ><LockKeyhole v-if="item.Authenticated" aria-label="已设置认证" /><span
          class="grow"
        /><button
          :disabled="busy"
          @click="
            testing = item.Name;
            request('test', { Target: item.Name });
          "
        >
          <Cable />{{ testing === item.Name ? "测试中…" : "测试连接" }}</button
        ><button title="编辑代理" :disabled="busy" @click="open('edit', item)">
          <Pencil /></button
        ><button
          title="删除代理"
          :disabled="busy"
          @click="open('delete', item)"
        >
          <Trash2 />
        </button>
      </div>
      <div class="endpoint">
        <code>{{ item.Endpoint }}</code><span
          >请求超时 {{ item.Timeout }} 秒</span
        ><span v-if="item.Backup">备用 {{ item.Backup }}</span>
      </div>
      <div class="rule" v-for="key in keys" :key="key">
        <template v-if="item[key]?.length"
          ><small>{{ fields[key][0] }}</small
          ><span v-for="r in item[key]" :key="r" class="status">{{
            r
          }}</span></template
        >
      </div>
    </div>
    <details>
      <summary>连接规则</summary>
      <p>
        拉取优先使用本次选择。自动匹配依次检查项目、仓库和默认代理。未匹配或命中绕过规则时直连。
      </p>
      <p>
        拉取失败后最多切换一次备用代理，不回退直连。测试仅检查到 Docker Hub
        的连接。
      </p>
      <p v-if="!store.data?.ImageRetry">
        当前管理服务会将请求超时用于整次拉取。请同步更新管理服务以延长拉取时间。
      </p>
    </details>
    <div
      class="shade"
      v-if="dialog"
      @keydown.esc.stop.prevent="!busy && close()"
    >
      <form ref="editor" @submit.prevent="submit" autocomplete="off">
        <header>
          <h2>
            {{
              dialog === "new"
                ? "添加代理"
                : dialog === "edit"
                  ? "编辑代理"
                  : "删除代理"
            }}
          </h2>
          <span class="grow" /><button
            type="button"
            title="关闭"
            :disabled="busy"
            @click="close"
          >
            <X />
          </button>
        </header>
        <article>
          <template v-if="dialog === 'delete'"
            ><p>所属规则将一起移除，未匹配其他规则的拉取可能会直连。</p>
            <label
              >输入 {{ p.Name }} 确认删除<input
                v-model="confirm"
                required /></label
          ></template>
          <template v-else>
            <div class="pair">
              <label
                >名称<input
                  v-model.trim="p.Name"
                  required
                  maxlength="40"
                  :disabled="dialog === 'edit'"
                  placeholder="例如 本地代理"
              /></label>
              <label
                >请求超时（秒）<input
                  type="number"
                  min="5"
                  max="45"
                  required
                  v-model.number="p.Timeout"
              /></label>
            </div>
            <small v-if="store.data?.ImageRetry"
              >请求超时用于查询、登录、测试和推送。拉取镜像时每个已保存代理最多尝试
              10 分钟。</small
            >
            <label
              >代理地址<input
                type="text"
                v-model.trim="p.Endpoint"
                placeholder="http://主机:端口"
                required
                maxlength="512"
            /></label>
            <div class="row">
              <button type="button" @click="preset">
                填入 NekoClash 默认地址</button
              ><small>HTTP · HTTPS · SOCKS5 · SOCKS5h</small>
            </div>
            <div class="pair">
              <label
                >用户名<input
                  :disabled="forget"
                  v-model="username"
                  :required="!!password && !forget"
                  autocomplete="off"
              /></label>
              <label
                >密码<input
                  type="password"
                  :disabled="forget"
                  v-model="password"
                  :required="!!username && !forget"
                  autocomplete="new-password"
              /></label>
            </div>
            <label class="check" v-if="p.Authenticated"
              ><input
                type="checkbox"
                v-model="forget"
              />清除已有认证（两栏留空则保留）</label
            >
            <label class="check"
              ><input
                type="checkbox"
                v-model="p.Default"
              />设为默认拉取代理</label
            >
            <div class="backup">
              备用代理<ChoiceMenu
                v-model="p.Backup"
                label="备用代理"
                :items="backups"
                placeholder="请选择备用代理"
              />
            </div>
            <details :open="keys.some((k) => p[k]?.length)">
              <summary>按项目或仓库匹配</summary>
              <label v-for="k in keys" :key="k"
                >{{ fields[k][0]
                }}<input v-model.trim="rules[k]" :placeholder="fields[k][1]"
              /></label>
            </details>
          </template>
          <p class="error" v-if="error" role="alert">{{ error }}</p>
        </article>
        <footer>
          <button type="button" :disabled="busy" @click="close">取消</button
          ><button
            class="primary"
            :disabled="busy || (dialog === 'delete' && confirm !== p.Name)"
          >
            {{ dialog === "delete" ? "确认删除" : "保存配置" }}
          </button>
        </footer>
      </form>
    </div>
  </section>
</template>
<style scoped>
.proxies > .tools {
  padding-bottom: 14px;
  border-bottom: 1px solid var(--line);
}
.proxies .empty {
  padding: 35px 0 28px;
  font-size: 13px;
  text-align: center;
}
.network-icon {
  display: inline-flex;
  padding: 7px;
  border-radius: 8px;
  background: var(--tint);
}
.profile .row button {
  font-size: 13px;
  min-height: 32px;
  padding: 5px 8px;
}
.profile .row button[title] {
  border-color: transparent;
  background: transparent;
  color: var(--muted);
}
.profile .row button[title]:hover {
  color: var(--blue);
  background: var(--tint);
}
.profile .row button[title="删除代理"]:hover {
  color: var(--danger);
  background: var(--warnbg);
}
.profile .row button[title] svg {
  color: currentColor;
}
.endpoint {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 14px;
  margin: 8px 0 0;
  font-size: 12px;
  color: var(--muted);
}
.endpoint code {
  font-size: 13px;
  color: var(--fg);
}
.backup {
  display: grid;
  gap: 5px;
  font-size: 13px;
  margin-bottom: 14px;
}
.proxies > details {
  font-size: 13px;
}

.row,
.rule {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.profile {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 12px 14px;
  background: var(--bg);
  margin: 12px 0;
  overflow-wrap: anywhere;
}
.profile strong {
  font-size: 15px;
}
.profile p,
details p {
  font-size: 13px;
  color: var(--muted);
  line-height: 1.7;
  margin: 9px 0;
}
.rule:not(:empty) {
  margin-top: 6px;
}
.row svg {
  color: var(--blue);
}
article .row {
  margin-bottom: 14px;
}
article p + label {
  margin-top: 15px;
}
article label.check {
  display: flex;
}
.result {
  color: var(--good);
  background: var(--okbg);
  padding: 10px 14px;
  border-radius: 6px;
}
</style>
