<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import {
  Server,
  KeyRound,
  FolderOpen,
  LogOut,
  Plus,
  X,
  ArrowDownToLine,
  RefreshCw,
} from "@lucide/vue";
import PullConnection from "./PullConnection.vue";
import RegistryCertificates from "./RegistryCertificates.vue";
import { call, useEngine } from "./store";
const store = useEngine();

type View = { Hosts: string[]; Revision: string };
const props = defineProps<{
  image?: string;
  proxy: string;
  allowPull?: boolean;
  allowBrowse?: boolean;
}>();
const emit = defineEmits<{
  visible: [boolean];
  pull: [string, string];
  browse: [string, string];
  changed: [string[]];
  connection: [string];
}>();
const dialog = ref<HTMLDialogElement>();
const hosts = ref<string[]>([]),
  revision = ref("");
const state = ref<"list" | "new" | "replace" | "remove">("list");
const site = ref(""),
  user = ref(""),
  password = ref(""),
  connection = ref("");
const busy = ref(false),
  error = ref(""),
  message = ref(""),
  loaded = ref(false);
const target = computed(() => {
  const value = props.image?.trim().split("/")[0] || "";
  return /^[a-z0-9][a-z0-9.-]*(?::[0-9]{1,5})?$/.test(value) &&
    /[.:]/.test(value)
    ? value
    : "";
});
const saved = computed(
  () => target.value && hosts.value.includes(target.value),
);
const title = computed(
  () =>
    ({
      list: "仓库登录",
      new: "登录镜像仓库",
      replace: "更新仓库登录",
      remove: "退出仓库登录",
    })[state.value],
);
function apply(view: View) {
  hosts.value = view.Hosts;
  revision.value = view.Revision;
  loaded.value = true;
}
async function load() {
  busy.value = true;
  error.value = "";
  loaded.value = false;
  try {
    apply(await call({ Action: "registry-accounts" }));
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}
onMounted(() => {
  if (props.image !== undefined) load();
});
watch(site, () => {
  password.value = "";
});
function reset() {
  user.value = "";
  password.value = "";
  site.value = "";
  error.value = "";
  message.value = "";
  state.value = "list";
}
function edit(host = "", remove = false) {
  reset();
  site.value = host;
  state.value = remove
    ? "remove"
    : hosts.value.includes(host)
      ? "replace"
      : "new";
}
async function open() {
  if (busy.value) return;
  reset();
  connection.value = props.proxy;
  emit("visible", true);
  dialog.value?.showModal();
  await load();
  if (loaded.value && target.value && !saved.value) edit(target.value);
  else if (loaded.value && !hosts.value.length) edit();
}
function close() {
  if (busy.value) return;
  reset();
  connection.value = "";
  dialog.value?.close();
  emit("visible", false);
}
function pull(host: string) {
  const route = connection.value;
  close();
  emit("pull", host + "/", route);
}
function browse(host: string) {
  const route = connection.value;
  close();
  emit("browse", host, route);
}
async function submit() {
  if (busy.value || state.value === "list") return;
  const remove = state.value === "remove";
  const host = site.value.trim().toLowerCase();
  if (!remove && state.value === "new" && hosts.value.includes(host)) {
    error.value = "此仓库已经登录，请返回列表选择更新登录。";
    return;
  }
  busy.value = true;
  error.value = "";
  try {
    const response = call({
      Action: remove ? "registry-logout" : "registry-login",
      Registry: host,
      Revision: revision.value,
      Confirm: state.value === "new" ? "" : host,
      ...(!remove
        ? {
            Login: { Username: user.value, Password: password.value },
            Proxy: connection.value,
          }
        : {}),
    });
    password.value = "";
    apply(await response);
    emit("changed", hosts.value);
    reset();
    message.value = host + (remove ? " 已退出登录" : " 已登录");
    if (!remove && props.image !== undefined && host === target.value) {
      emit("connection", connection.value);
      busy.value = false;
      close();
    }
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <div v-if="image !== undefined" class="match">
    <span v-if="!loaded">{{
      busy ? "正在检查仓库登录…" : "无法读取仓库登录信息"
    }}</span>
    <span v-else-if="saved" class="status running">已登录 · {{ target }}</span>
    <small v-else-if="target">匿名拉取</small>
    <span v-else class="grow"></span>
    <button type="button" @click="open" :disabled="busy">
      <KeyRound />{{ saved ? "管理登录" : "仓库登录" }}
    </button>
  </div>
  <button
    v-else
    class="entry"
    type="button"
    title="仓库登录"
    aria-label="仓库登录"
    @click="open"
  >
    <KeyRound /><span>仓库登录</span>
  </button>
  <Teleport to="#dialogs">
    <dialog
      ref="dialog"
      :aria-label="title"
      @cancel.prevent="close"
      @keydown.esc.stop.prevent="close"
    >
      <form @submit.prevent="submit" autocomplete="off">
        <header>
          <h2><KeyRound />{{ title }}</h2>
          <span class="grow"></span>
          <RegistryCertificates
            v-if="store.data?.RegistryCA"
            :host="site"
            :proxy="connection"
            :disabled="busy"
          />
          <button
            type="button"
            title="关闭仓库登录"
            :disabled="busy"
            @click="close"
          >
            <X />
          </button>
        </header>
        <article>
          <p class="ok" role="status" v-if="message">{{ message }}</p>
          <template v-if="state === 'list'">
            <p v-if="busy">正在读取登录信息…</p>
            <template v-else-if="loaded">
              <small>本机管理员共用登录凭据，公开搜索仍为匿名访问。</small>
              <div class="site" v-for="host in hosts" :key="host">
                <strong><Server />{{ host }}</strong>
                <div class="buttons">
                  <button
                    v-if="allowBrowse"
                    type="button"
                    @click="browse(host)"
                  >
                    <FolderOpen />浏览目录
                  </button>
                  <button v-if="allowPull" type="button" @click="pull(host)">
                    <ArrowDownToLine />拉取镜像
                  </button>
                  <button type="button" @click="edit(host)">
                    <RefreshCw />更新登录
                  </button>
                  <button
                    class="logout"
                    type="button"
                    @click="edit(host, true)"
                  >
                    <LogOut />退出登录
                  </button>
                </div>
              </div>
              <p v-if="!hosts.length" class="blank">
                <Server />尚未登录任何仓库
              </p>
            </template>
          </template>
          <template v-else-if="state === 'remove'">
            <p>
              确认退出 <strong>{{ site }}</strong>？
            </p>
            <p class="notice">
              将清除本机凭据。后续拉取和部署改为匿名访问，不影响本地镜像和运行中的容器。
            </p>
          </template>
          <fieldset v-else :disabled="busy">
            <label
              >仓库地址<input
                required
                v-model.trim="site"
                :readonly="state === 'replace'"
                placeholder="registry.example.org:5000"
                maxlength="253"
                spellcheck="false"
                autocomplete="off"
            /></label>
            <div class="buttons presets" v-if="state === 'new'">
              <button
                type="button"
                v-for="host in ['docker.io', 'ghcr.io', 'quay.io']"
                :key="host"
                @click="site = host"
              >
                {{ host }}
              </button>
            </div>
            <label
              >用户名<input
                required
                v-model="user"
                maxlength="256"
                autocomplete="off"
                spellcheck="false"
            /></label>
            <label
              >密码或访问令牌<input
                required
                v-model="password"
                type="password"
                maxlength="16384"
                autocomplete="new-password"
            /></label>
            <PullConnection v-model="connection" label="登录连接" />
            <small class="hint">
              <template v-if="!store.data?.RegistryCA"
                >自定义 CA 需要将本机管理服务更新到 0.6.6 或更高版本。</template
              >仅登录可信的 HTTPS 仓库。凭据加密保存在
              NAS，供本机管理员共用。仅拉取镜像时建议使用只读令牌。</small
            >
          </fieldset>
          <p class="error" role="alert" v-if="error">{{ error }}</p>
        </article>
        <footer v-if="state === 'list'">
          <button type="button" :disabled="busy" @click="load">刷新</button>
          <button
            type="button"
            class="primary"
            :disabled="busy || !loaded"
            @click="edit()"
          >
            <Plus />添加仓库
          </button>
        </footer>
        <footer v-else>
          <button type="button" :disabled="busy" @click="reset">
            返回列表
          </button>
          <button class="primary" :disabled="busy">
            {{
              busy
                ? "处理中…"
                : state === "remove"
                  ? "确认退出"
                  : state === "replace"
                    ? "验证并替换"
                    : "登录并保存"
            }}
          </button>
        </footer>
      </form>
    </dialog>
  </Teleport>
</template>
<style scoped>
dialog {
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 12px;
  color: var(--fg);
  background: var(--bg);
  width: min(560px, 94vw);
  max-height: 94vh;
}
dialog h2 {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
}
dialog h2 svg {
  color: var(--blue);
  width: 18px;
  height: 18px;
}
dialog header > button:last-child {
  padding: 6px;
  border-color: transparent;
  background: transparent;
}
dialog header > button:last-child:hover {
  background: var(--tint);
}
dialog {
  box-shadow: var(--shadow);
}
dialog footer {
  background: var(--nav);
}
dialog::backdrop {
  background: #07122280;
}
form {
  width: 100%;
  max-height: 91vh;
  box-shadow: none;
}
fieldset {
  border: 0;
  margin: 0;
  padding: 0;
  min-width: 0;
}
.match,
.buttons {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
}
.match {
  justify-content: space-between;
  margin-bottom: 12px;
  font-size: 13px;
}
.match span,
article {
  overflow-wrap: anywhere;
}
.match button,
.buttons button {
  font-size: 13px;
  padding: 5px 9px;
}
.presets {
  margin: -4px 0 14px;
}
.site {
  padding: 14px 0;
  border-bottom: 1px solid var(--line);
}
.hint {
  display: block;
  margin-bottom: 9px;
}
.hint {
  margin: 14px 0 0;
}
.ok {
  color: var(--good);
  margin-bottom: 12px;
}
@media (max-width: 1020px) {
  .entry span {
    display: none;
  }
}

.site strong {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 10px;
  font-size: 14px;
}
.site strong svg {
  color: var(--blue);
}
.site .buttons button {
  font-size: 12px;
  padding: 5px 8px;
  gap: 5px;
}
.site .buttons svg {
  width: 14px;
  height: 14px;
}
.site:last-child {
  border-bottom: none;
  padding-bottom: 0;
}
.presets button {
  font-family: ui-monospace, monospace;
  font-size: 12px;
  padding: 3px 9px;
  background: var(--nav);
  border-radius: 18px;
}
.logout:hover {
  color: var(--warn);
  border-color: var(--warn);
}

.blank {
  display: grid;
  gap: 10px;
  justify-items: center;
  padding: 34px 10px;
  color: var(--muted);
  font-size: 13px;
}
.blank svg {
  height: 26px;
  width: 26px;
}
</style>
