<script setup lang="ts">
import { computed, ref, onMounted, onUnmounted, watch, nextTick } from "vue";
import {
  ArrowLeft,
  ArrowDownToLine,
  Search,
  Tags,
  BadgeCheck,
  Star,
  ChevronLeft,
  ChevronRight,
  Globe,
  LoaderCircle,
} from "@lucide/vue";
import { call, useEngine } from "./store";
import PrivateRegistry from "./PrivateRegistry.vue";
import PullConnection from "./PullConnection.vue";

type Repo = {
  Name: string;
  Description: string;
  Official: boolean;
  Stars: number;
  Pulls: number;
};
type Tag = { Name: string; Digest: string; Size: number; Platforms: string[] };
type Page = { More: boolean; Repositories: Repo[]; Tags: Tag[] };
const emit = defineEmits<{ pull: [image: string] }>();
const store = useEngine();
const source = ref("docker.io"),
  term = ref("");
const proxy = defineModel<string>({ required: true });
const results = ref<Page>(),
  tags = ref<Page>();
const page = ref(1),
  tagPage = ref(1),
  repo = ref(""),
  searched = ref("");
const busy = ref(false),
  error = ref(""),
  pinned = ref(false),
  manual = ref("");
const connection = ref<InstanceType<typeof PullConnection>>();
const list = ref<HTMLElement>();
const activePage = computed(() => (repo.value ? tagPage.value : page.value));
const current = computed(() => (repo.value ? tags.value : results.value));
const reference = computed(() => source.value + "/" + repo.value);
const arch = computed(() =>
  store.data?.Info.Host.Arch === "x86_64"
    ? "amd64"
    : store.data?.Info.Host.Arch,
);
const count = new Intl.NumberFormat("zh-CN", {
  notation: "compact",
  maximumFractionDigits: 1,
});
const size = (n: number) =>
  n < 1048576
    ? Math.ceil(n / 1024) + " KiB"
    : (n / 1048576).toFixed(1) + " MiB";
const validTag = computed(() =>
  /^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$/.test(manual.value),
);
let serial = 0;
let controller: AbortController | undefined;
function cancel() {
  controller?.abort();
  serial++;
  busy.value = false;
  error.value = "";
}
function back() {
  cancel();
  repo.value = "";
  manual.value = "";
  pinned.value = false;
  tags.value = undefined;
  tagPage.value = 1;
}
function reset() {
  back();
  results.value = undefined;
  searched.value = "";
  page.value = 1;
}
const hosts = ref<string[]>([]);
const accountError = ref("");
const site = computed(() =>
  source.value.startsWith("private:") ? source.value.slice(8) : "",
);
const privateList = ref<InstanceType<typeof PrivateRegistry>>();
let version = 0;
function updateHosts(next: string[], changed = true) {
  version++;
  hosts.value = next;
  accountError.value = "";
  if (site.value && !next.includes(site.value)) source.value = "docker.io";
  else if (site.value && changed) privateList.value?.catalog();
}
async function refreshHosts() {
  if (!store.data?.PrivateCatalog) return;
  const request = ++version;
  try {
    const data = await call({ Action: "registry-accounts" });
    if (request === version) updateHosts(data.Hosts, false);
  } catch (e) {
    if (request === version) accountError.value = (e as Error).message;
  }
}
onMounted(refreshHosts);
function browse(host: string) {
  if (!hosts.value.includes(host)) hosts.value = [...hosts.value, host];
  if (site.value === host) {
    term.value = "";
    privateList.value?.catalog();
  } else source.value = "private:" + host;
}
defineExpose({ browse, updateHosts });
watch(source, () => {
  term.value = "";
  reset();
});
onUnmounted(cancel);
async function load(name: string, n: number) {
  controller?.abort();
  controller = new AbortController();
  const id = ++serial;
  error.value = "";
  busy.value = true;
  if (name) {
    tags.value = undefined;
    tagPage.value = n;
  } else {
    results.value = undefined;
    page.value = n;
  }
  try {
    const data: Page = await call(
      {
        Action: name ? "registry-tags" : "registry-search",
        Target: name || searched.value,
        Registry: source.value,
        Proxy: proxy.value,
        Page: n,
      },
      controller.signal,
    );
    if (id !== serial) return;
    if (name) tags.value = data;
    else results.value = data;
  } catch (e) {
    if (id === serial) error.value = (e as Error).message;
  } finally {
    if (id === serial) {
      busy.value = false;
      await nextTick();
      list.value?.scrollTo(0, 0);
    }
  }
}
function selectRepo(name: string) {
  back();
  repo.value = name;
  load(name, 1);
}
function search() {
  if (site.value) {
    const value = term.value.trim();
    if (!value) privateList.value?.catalog();
    else privateList.value?.lookup(value);
    return;
  }
  const value = term.value.trim().toLowerCase();
  if (!value || busy.value) return;
  reset();
  const name = value.startsWith(source.value + "/")
    ? value.slice(source.value.length + 1)
    : value;
  if (name.includes("/")) {
    selectRepo(name);
    return;
  }
  searched.value = name;
  load("", 1);
}
function selectTag(t: Tag) {
  if (pinned.value && !t.Digest) return;
  emit(
    "pull",
    reference.value + (pinned.value ? "@" + t.Digest : ":" + t.Name),
  );
}
</script>
<template>
  <section class="catalog">
    <form class="lookup" @submit.prevent="search" autocomplete="off">
      <div class="query">
        <select v-model="source" :title="site || source" aria-label="镜像来源">
          <option value="docker.io">Docker Hub</option>
          <option value="quay.io">Quay.io</option>
          <optgroup v-if="hosts.length" label="已登录仓库">
            <option
              v-for="host in hosts"
              :key="host"
              :value="'private:' + host"
            >
              私有 · {{ host }}
            </option>
          </optgroup>
        </select>
        <label class="search"
          ><Search /><input
            v-model="term"
            :placeholder="
              site ? '镜像路径，如 team/app' : '搜索关键词或命名空间/镜像名'
            "
            :aria-label="site ? '私有镜像路径' : '搜索镜像仓库'"
            :maxlength="site ? 255 : 220"
            :required="!site"
        /></label>
        <button class="primary" :disabled="busy || (!site && !term.trim())">
          {{ site ? (term.trim() ? "查询标签" : "浏览目录") : "搜索" }}
        </button>
      </div>
      <PullConnection ref="connection" v-model="proxy" label="仓库连接" />
    </form>
    <div v-if="accountError" class="notice" role="alert">
      {{ accountError }}<button @click="refreshHosts">刷新登录列表</button>
    </div>
    <small v-if="store.data?.RegistryAuth && !store.data.PrivateCatalog"
      >浏览私有仓库需要将本机管理服务更新到 0.6.5 或更高版本。</small
    >
    <PrivateRegistry
      v-if="site"
      ref="privateList"
      :key="site"
      :host="site"
      :proxy="proxy"
      @pull="emit('pull', $event)"
      @clear="term = ''"
    />
    <template v-else>
      <div v-if="repo" class="line">
        <button type="button" @click="back"><ArrowLeft />返回</button>
        <strong>{{ reference }}</strong><span class="grow"></span>
        <label class="check"
          ><input type="checkbox" v-model="pinned" />按摘要拉取</label
        >
      </div>
      <div v-if="repo && !pinned" class="line manual">
        <input
          v-model.trim="manual"
          aria-label="指定标签"
          placeholder="直接输入标签，如 latest"
          maxlength="128"
          @keydown.enter.prevent="
            validTag && emit('pull', reference + ':' + manual)
          "
        />
        <button
          :disabled="!validTag"
          @click="emit('pull', reference + ':' + manual)"
        >
          拉取指定标签
        </button>
      </div>
      <div v-if="busy" class="empty" role="status">
        <LoaderCircle class="spin" />{{
          repo ? "正在读取标签…" : "正在搜索仓库…"
        }}<button @click="cancel">取消查询</button>
      </div>
      <div v-else-if="error" class="notice" role="alert">
        <span>{{ error }}</span><span class="grow" /><button
          v-if="store.data?.ProxyProfiles"
          @click="connection?.focusMethod()"
        >
          检查代理</button
        ><button @click="load(repo, activePage)">重试</button>
      </div>
      <template v-else-if="current">
        <div class="line pager">
          <small>{{
            repo ? "镜像标签" : "“" + searched + "” 的搜索结果"
          }}</small><span class="grow" />
          <button
            title="上一页"
            :disabled="activePage === 1"
            @click="load(repo, activePage - 1)"
          >
            <ChevronLeft />
          </button>
          <span>第 {{ activePage }} 页</span>
          <button
            title="下一页"
            :disabled="!current.More"
            @click="load(repo, activePage + 1)"
          >
            <ChevronRight />
          </button>
        </div>
        <div class="results" ref="list">
          <template v-if="!repo">
            <div
              class="line item"
              v-for="item in current.Repositories"
              :key="item.Name"
            >
              <div class="grow">
                <div class="line heading">
                  <strong>{{ item.Name }}</strong><span
                    v-if="item.Official"
                    class="official"
                    ><BadgeCheck />官方镜像</span
                  >
                </div>
                <p v-if="item.Description">{{ item.Description }}</p>
                <small class="line" v-if="source === 'docker.io'"
                  ><Star />{{ count.format(item.Stars) }}<ArrowDownToLine />{{
                    count.format(item.Pulls)
                  }}
                  次拉取</small
                >
              </div>
              <button
                @click="emit('pull', source + '/' + item.Name + ':latest')"
                title="确认拉取 latest 标签"
              >
                <ArrowDownToLine />拉取 latest</button
              ><button @click="selectRepo(item.Name)"><Tags />查看标签</button>
            </div>
            <p v-if="!current.Repositories.length" class="empty">
              未找到公开镜像，请更换关键词或来源。
            </p>
          </template>
          <template v-else>
            <div class="line item" v-for="tag in current.Tags" :key="tag.Name">
              <div class="grow">
                <div class="line heading">
                  <strong>{{ tag.Name }}</strong><small v-if="tag.Size > 0">{{
                    size(tag.Size)
                  }}</small>
                </div>
                <small class="platform" v-if="tag.Platforms.length">{{
                  tag.Platforms.join(" · ")
                }}</small>
                <small v-else>平台信息未知</small>
                <small class="hash" v-if="tag.Digest" :title="tag.Digest">{{
                  tag.Digest
                }}</small>
                <small
                  class="warn"
                  v-if="
                    tag.Platforms.length &&
                    arch &&
                    !tag.Platforms.some((p) => p.split('/')[0] === arch)
                  "
                  >未列出本机 {{ arch }} 平台</small
                >
              </div>
              <button :disabled="pinned && !tag.Digest" @click="selectTag(tag)">
                <ArrowDownToLine />拉取
              </button>
            </div>
            <p v-if="!current.Tags.length" class="empty">未找到可用标签。</p>
          </template>
        </div>
      </template>
      <div v-else-if="!repo" class="empty">
        <Globe />
        <h2>搜索公开镜像</h2>
        <small>输入关键词搜索，或填写命名空间和镜像名查看标签。</small>
        <div class="line">
          <button
            v-for="example in ['nginx', 'busybox', 'redis']"
            :key="example"
            @click="
              term = example;
              search();
            "
          >
            {{ example }}
          </button>
        </div>
        <small v-if="store.data?.PrivateCatalog">{{
          hosts.length
            ? "在「镜像来源」中选择已登录仓库，浏览私有镜像。"
            : "要浏览私有镜像，请先点击「仓库登录」。"
        }}</small>
      </div>
      <button v-else @click="load(repo, tagPage)">重新查询标签</button>
    </template>
  </section>
</template>
<style scoped>
.catalog {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: 12px;
  margin-top: 18px;
}
.lookup {
  display: grid;
  align-items: start;
  grid-template-columns: minmax(0, 1fr) minmax(218px, 29%);
  gap: 18px;
  width: 100%;
  box-shadow: none;
  max-height: none;
}
.query,
.line,
.official {
  display: flex;
  align-items: center;
  gap: 9px;
}
.query {
  min-width: 0;
  padding-top: 25px;
  align-self: start;
}
.query select {
  max-width: 36%;
  text-overflow: ellipsis;
}
.search,
.grow {
  flex: 1;
  min-width: 0;
}
.search input {
  width: 100%;
}
.lookup :deep(.connection small:not(.error)) {
  display: none;
}
.results {
  border: 1px solid var(--line);
  border-radius: 9px;
  max-height: max(240px, calc(100dvh - 237px));
  overflow: auto;
}
.catalog:has(.manual) .results {
  max-height: max(240px, calc(100dvh - 346px));
}
.item {
  padding: 13px 16px;
  gap: 18px;
}
.item + .item {
  border-top: 1px solid var(--line);
}
.item:hover {
  background: var(--nav);
}
.heading {
  flex-wrap: wrap;
  margin-bottom: 3px;
}
strong,
p,
small {
  overflow-wrap: anywhere;
}
p {
  font-size: 13px;
  color: var(--muted);
  margin: 4px 0;
}
.official {
  color: var(--blue);
  gap: 4px;
  font-size: 12px;
}
.official svg,
small svg {
  width: 14px;
  height: 14px;
}
.pager {
  font-size: 13px;
}
.pager button {
  padding: 5px;
}
.hash,
.platform,
.warn {
  display: block;
}
.hash {
  font-family: monospace;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: min(100%, 72ch);
}
.warn {
  color: var(--warn);
}
.manual input {
  flex: 1;
}
@media (max-width: 960px) {
  .lookup {
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
  }
  .query {
    padding-top: 0;
  }
  .lookup :deep(.method label) {
    display: flex;
    align-items: center;
    white-space: nowrap;
  }
  .heading {
    gap: 4px;
  }
  .item {
    padding: 12px;
  }
}
</style>
