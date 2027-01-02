<script setup lang="ts">
import { computed, ref, nextTick } from "vue";
import { ShieldCheck, Plus, X, Upload } from "@lucide/vue";
import { call } from "./store";
import PullConnection from "./PullConnection.vue";

type Cert = {
  Subject: string;
  Issuer: string;
  Fingerprint: string;
  NotBefore: string;
  NotAfter: string;
};
type Entry = { Host: string; Revision: string; Certificates: Cert[] };
const props = defineProps<{ host: string; proxy: string; disabled: boolean }>();
const active = ref(false);
const dialog = ref<HTMLDialogElement>(),
  article = ref<HTMLElement>();
const entries = ref<Entry[]>([]);
const mode = ref<"list" | "edit" | "preview" | "remove">("list");
const title = computed(
  () =>
    ({
      list: "仓库 CA 证书",
      edit: "导入 CA 证书",
      preview: "确认信任 CA",
      remove: "移除 CA 证书",
    })[mode.value],
);
const site = ref(""),
  pem = ref(""),
  route = ref("");
const current = computed(() =>
  entries.value.find((e) => e.Host === site.value.trim().toLowerCase()),
);
const preview = ref<Entry>();
const busy = ref(false),
  loaded = ref(false),
  error = ref(""),
  message = ref(""),
  confirmed = ref(false);
const date = (s: string) => new Date(s).toLocaleDateString("zh-CN");
function expiry(item: Entry) {
  const days = Math.floor(
    (Math.min(...item.Certificates.map((c) => Date.parse(c.NotAfter))) -
      Date.now()) /
      86400000,
  );
  if (days < 0) return "已过期";
  if (days <= 30) return days === 0 ? "不足一天到期" : days + " 天后到期";
  return "";
}
function reset() {
  mode.value = "list";
  error.value = "";
  message.value = "";
  site.value = "";
  pem.value = "";
  preview.value = undefined;
  confirmed.value = false;
}
function close() {
  if (busy.value) return;
  reset();
  active.value = false;
  route.value = "";
  dialog.value?.close();
}
function edit(host = "") {
  reset();
  site.value = host;
  mode.value = "edit";
}
async function run(action: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  message.value = "";
  try {
    await action();
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
    await nextTick();
    article.value?.scrollTo(0, 0);
  }
}
async function load(initial = false) {
  await run(async () => {
    loaded.value = false;
    entries.value = await call({ Action: "registry-ca-list" });
    loaded.value = true;
    if (
      initial &&
      (!entries.value.length ||
        (props.host &&
          !entries.value.some((e) => e.Host === props.host.toLowerCase())))
    ) {
      edit(props.host);
    }
  });
}
function open() {
  reset();
  active.value = true;
  route.value = props.proxy;
  dialog.value?.showModal();
  load(true);
}
function test(item: Entry) {
  run(async () => {
    await call({
      Action: "registry-ca-test",
      Registry: item.Host,
      Revision: item.Revision,
      Proxy: route.value,
    });
    message.value = item.Host + " 证书链和主机名验证通过";
  });
}
function checkText(text: string) {
  if (new TextEncoder().encode(text).length > 65536)
    throw Error("文件不能超过 64 KiB");
  if (
    /PRIVATE KEY/i.test(text) ||
    !text.trim().startsWith("-----BEGIN CERTIFICATE-----")
  )
    throw Error("请只选择 PEM 格式的 CA 公共证书，不要上传私钥。");
}
function readFile(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file) return;
  pem.value = "";
  run(async () => {
    if (file.size > 65536) throw Error("文件不能超过 64 KiB");
    const text = await file.text();
    checkText(text);
    pem.value = text;
  });
}
function submit() {
  if (mode.value === "list") return;
  run(async () => {
    const host = site.value.trim().toLowerCase();
    if (mode.value === "edit") {
      checkText(pem.value);
      preview.value = await call({
        Action: "registry-ca-preview",
        Registry: host,
        CertificatePEM: pem.value,
      });
      mode.value = "preview";
      confirmed.value = false;
      return;
    }
    const remove = mode.value === "remove";
    if (!remove && (!confirmed.value || !preview.value)) return;
    entries.value = await call({
      Action: remove ? "registry-ca-remove" : "registry-ca-save",
      Registry: host,
      Revision: current.value?.Revision || "",
      Confirm: remove ? host : preview.value?.Revision,
      ...(!remove ? { CertificatePEM: pem.value, Proxy: route.value } : {}),
    });
    reset();
    message.value = host + (remove ? " 已移除自定义 CA" : " 已验证并保存 CA");
  });
}
</script>
<template>
  <button
    type="button"
    :disabled="disabled"
    title="管理仓库 CA 证书"
    @click="open"
  >
    <ShieldCheck />CA 证书
  </button>
  <Teleport to="#dialogs">
    <dialog
      ref="dialog"
      :aria-label="title"
      @cancel.prevent="close"
      @keydown.esc.stop.prevent="close"
    >
      <form v-if="active" @submit.prevent="submit" autocomplete="off">
        <header>
          <h2><ShieldCheck />{{ title }}</h2>
          <span class="grow"></span
          ><button
            type="button"
            title="关闭证书管理"
            :disabled="busy"
            @click="close"
          >
            <X />
          </button>
        </header>
        <article ref="article">
          <p v-if="error" role="alert" class="error">{{ error }}</p>
          <p v-if="message" role="status" class="ok">{{ message }}</p>
          <template v-if="mode === 'list'">
            <small
              >CA
              按仓库地址和端口匹配，由本机管理员共用。退出登录后仍保留。</small
            >
            <p v-if="!entries.length && loaded" class="blank">
              <ShieldCheck />尚未配置自定义 CA
            </p>
            <div v-for="item in entries" :key="item.Host" class="site">
              <div class="line">
                <strong>{{ item.Host }}</strong><small
                  v-if="expiry(item)"
                  class="warning"
                  >{{ expiry(item) }}</small
                >
              </div>
              <details>
                <summary>
                  {{ item.Certificates.length }} 张 CA 证书 · 查看指纹和有效期
                </summary>
                <section v-for="c in item.Certificates" :key="c.Fingerprint">
                  <b>{{ c.Subject }}</b><small>签发者 {{ c.Issuer }}</small
                  ><small
                    >{{ date(c.NotBefore) }} 至 {{ date(c.NotAfter) }}</small
                  >
                  <code>SHA-256 {{ c.Fingerprint }}</code>
                </section>
              </details>
              <div class="line">
                <button type="button" :disabled="busy" @click="test(item)">
                  测试连接
                </button>
                <button type="button" :disabled="busy" @click="edit(item.Host)">
                  替换
                </button>
                <button
                  type="button"
                  :disabled="busy"
                  @click="
                    reset();
                    site = item.Host;
                    mode = 'remove';
                  "
                >
                  移除
                </button>
              </div>
            </div>
          </template>
          <template v-else-if="mode === 'edit'">
            <label
              >仓库地址<input
                v-model.trim="site"
                :disabled="busy"
                required
                placeholder="registry.example.org:5000"
                maxlength="253"
                spellcheck="false"
            /></label>
            <label class="file"
              ><Upload />选择证书文件<input
                type="file"
                accept=".crt,.pem,.cer"
                :disabled="busy"
                @change="readFile"
            /></label>
            <label
              >CA 公共证书<textarea
                v-model="pem"
                :disabled="busy"
                required
                rows="5"
                maxlength="65536"
                spellcheck="false"
                placeholder="粘贴 PEM 证书，或从上方选择文件"
              />
            </label>
            <small
              >仅接受 PEM 格式，最多 8 张、合计 64
              KiB。请勿提交私钥或服务器叶证书。</small
            >
          </template>
          <template v-else-if="mode === 'preview' && preview">
            <strong>{{ preview.Host }}</strong>
            <p v-if="current" class="notice">
              验证成功后将替换该仓库现有的全部 CA 证书。
            </p>
            <section v-for="c in preview.Certificates" :key="c.Fingerprint">
              <b>{{ c.Subject }}</b><small>签发者 {{ c.Issuer }}</small>
              <small>{{ date(c.NotBefore) }} 至 {{ date(c.NotAfter) }}</small>
              <code>SHA-256 {{ c.Fingerprint }}</code>
            </section>
            <small
              >验证通过 HTTPS
              进行，不发送登录凭据。保存后，登录、浏览和拉取均信任这些
              CA。</small
            >
            <label class="check"
              ><input
                type="checkbox"
                v-model="confirmed"
                :disabled="busy"
              />我已核对仓库地址和证书指纹</label
            >
          </template>
          <template v-else-if="mode === 'remove'">
            <strong>{{ site }}</strong>
            <p class="notice">
              将移除该仓库的全部自定义
              CA，保留登录信息。系统若不信任其证书，浏览、拉取和部署可能失败。
            </p>
          </template>
          <fieldset
            v-if="mode === 'preview' || (mode === 'list' && entries.length)"
            :disabled="busy"
          >
            <PullConnection v-model="route" label="验证连接" />
          </fieldset>
        </article>
        <footer v-if="mode === 'list'">
          <button type="button" :disabled="busy" @click="load()">刷新</button>
          <button
            type="button"
            class="primary"
            :disabled="busy || !loaded"
            @click="edit()"
          >
            <Plus />导入 CA
          </button>
        </footer>
        <footer v-else>
          <button
            type="button"
            :disabled="busy"
            @click="mode === 'preview' ? (mode = 'edit') : reset()"
          >
            {{ mode === "preview" ? "返回修改" : "返回列表" }}
          </button>
          <button
            class="primary"
            :disabled="busy || (mode === 'preview' && !confirmed)"
          >
            {{
              busy
                ? "处理中…"
                : mode === "edit"
                  ? "预览证书"
                  : mode === "preview"
                    ? "验证并保存"
                    : "确认移除"
            }}
          </button>
        </footer>
      </form>
    </dialog>
  </Teleport>
</template>
<style scoped>
dialog {
  width: min(560px, 95vw);
  max-height: 94vh;
  padding: 0;
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--bg);
  color: var(--fg);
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
article {
  overflow-wrap: anywhere;
}
.line,
.file,
.check {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.file input {
  flex: 1;
  min-width: 0;
  font-size: 12px;
}
.check {
  margin-top: 16px;
}
.site {
  padding: 14px 0;
  border-bottom: 1px solid var(--line);
}
section {
  border-radius: 8px;
  background: var(--nav);
  padding: 12px;
  margin: 10px 0;
}
small,
code {
  display: block;
  margin: 5px 0;
}
code,
textarea {
  font: 12px/1.5 monospace;
  word-break: break-all;
}
code {
  user-select: all;
}
.ok {
  color: var(--good);
}
.warning {
  color: var(--warn);
}
fieldset {
  margin: 14px 0 0;
  padding: 0;
  border: 0;
  min-width: 0;
}

.site .line button {
  font-size: 13px;
  padding: 5px 10px;
}
.site .line:last-child button:last-child:hover {
  color: var(--warn);
  border-color: var(--warn);
}
.site details {
  font-size: 13px;
}
.warning {
  padding: 2px 6px;
  border-radius: 5px;
  background: var(--warnbg);
}
.file {
  padding: 12px;
  border: 1px dashed var(--line);
  border-radius: 8px;
  background: var(--nav);
}
.file svg {
  color: var(--blue);
}
.file input {
  border: 0;
  background: transparent;
  padding: 0;
}
textarea {
  width: 100%;
  min-height: 120px;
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
