<script setup lang="ts">
import { computed, ref, onMounted, onUnmounted, watch, nextTick } from "vue";
import {
  ArrowDownToLine,
  Search,
  BadgeCheck,
  Star,
  ChevronLeft,
  ChevronRight,
  Globe,
  Settings2,
  RefreshCw,
  X,
  LoaderCircle,
} from "@lucide/vue";
import { call, useEngine } from "./store";
import ChoiceMenu from "./ChoiceMenu.vue";
import RegistryTags from "./RegistryTags.vue";
import PullConnection from "./PullConnection.vue";

type Repo = {
  Name: string;
  Description: string;
  Official: boolean;
  Stars: number;
  Pulls: number;
};
type Page = { More: boolean; Repositories: Repo[]; Next?: string };
const props = defineProps<{
  transferBusy?: boolean;
  download: (image: string) => Promise<void>;
}>();
const store = useEngine();
const source = ref("docker.io"),
  term = ref("");
const proxy = defineModel<string>({ required: true });
const results = ref<Page>();
const page = ref(1),
  cursors = ref<string[]>([]),
  searched = ref(""),
  filter = ref("");
const busy = ref(false),
  error = ref(""),
  selected = ref(""),
  choosing = ref("");
const connection = ref<InstanceType<typeof PullConnection>>();
const list = ref<HTMLElement>();
const count = new Intl.NumberFormat("zh-CN", {
  notation: "compact",
  maximumFractionDigits: 1,
});
const hosts = ref<string[]>([]);
const accountError = ref("");
const sources = computed(() => [
  { value: "docker.io", label: "Docker Hub", hint: "公开仓库" },
  { value: "quay.io", label: "Quay.io", hint: "公开仓库" },
  ...hosts.value.map((h) => ({
    value: "private:" + h,
    label: h,
    hint: "已登录仓库",
  })),
]);
const isPrivate = computed(() => source.value.startsWith("private:"));
const host = computed(() =>
  isPrivate.value ? source.value.slice(8) : source.value,
);
const visible = computed(() =>
  (results.value?.Repositories || []).filter((item) =>
    item.Name.includes(filter.value.trim().toLowerCase()),
  ),
);
const hasNext = computed(() =>
  isPrivate.value
    ? !!results.value?.Next && !cursors.value.includes(results.value.Next)
    : !!results.value?.More,
);
const connectionOpen = ref(false);
const routeLabel = computed(() =>
  !proxy.value
    ? "自动匹配"
    : proxy.value === "@direct"
      ? "仅本次直连"
      : proxy.value.startsWith("@") && proxy.value !== "@"
        ? proxy.value.slice(1)
        : "临时代理",
);
async function inspectConnection() {
  connectionOpen.value = true;
  await nextTick();
  connection.value?.focusMethod();
}
let controller: AbortController | undefined;
function cancel() {
  controller?.abort();
  busy.value = false;
}
function clearSearch() {
  cancel();
  term.value = "";
  searched.value = "";
  filter.value = "";
  error.value = "";
  selected.value = "";
  choosing.value = "";
  results.value = undefined;
  page.value = 1;
  cursors.value = [];
  if (isPrivate.value) load(1);
}

let version = 0;
function updateHosts(next: string[], changed = true) {
  version++;
  hosts.value = next;
  accountError.value = "";
  if (isPrivate.value && !next.includes(host.value)) source.value = "docker.io";
  else if (isPrivate.value && changed) clearSearch();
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
function browse(name: string) {
  if (!hosts.value.includes(name)) hosts.value = [...hosts.value, name];
  if (source.value === "private:" + name) clearSearch();
  else source.value = "private:" + name;
}
defineExpose({ browse, updateHosts });
watch(source, clearSearch);
onUnmounted(cancel);

async function load(n: number) {
  if (proxy.value === "@") {
    inspectConnection();
    return;
  }
  cancel();
  const request = new AbortController();
  controller = request;
  error.value = selected.value = filter.value = "";
  busy.value = true;
  if (n > page.value && results.value?.Next)
    cursors.value.push(results.value.Next);
  cursors.value.length = isPrivate.value ? n - 1 : 0;
  page.value = n;
  results.value = undefined;
  try {
    const data: Page = await call(
      {
        ...(isPrivate.value
          ? { Action: "registry-catalog", Cursor: cursors.value.at(-1) || "" }
          : { Action: "registry-search", Target: searched.value, Page: n }),
        Registry: host.value,
        Proxy: proxy.value,
      },
      request.signal,
    );
    if (!request.signal.aborted) results.value = data;
  } catch (e) {
    if (!request.signal.aborted) error.value = (e as Error).message;
  } finally {
    if (!request.signal.aborted) busy.value = false;
  }
}
function openTags(name: string) {
  if (!name || props.transferBusy) return;
  if (proxy.value === "@") {
    inspectConnection();
    return;
  }
  choosing.value = name;
}
function search() {
  const value = term.value.trim().toLowerCase();
  if (isPrivate.value && !value) return clearSearch();
  if (!value) return;
  if (isPrivate.value || value.includes("/")) {
    let name = value.startsWith(host.value + "/")
      ? value.slice(host.value.length + 1)
      : value;
    if (!isPrivate.value && host.value === "docker.io" && !name.includes("/"))
      name = "library/" + name;
    openTags(name);
    return;
  }
  searched.value = value;
  load(1);
}
function move(index: number) {
  const next = visible.value[index];
  if (!next) return;
  selected.value = next.Name;
  list.value?.querySelectorAll<HTMLButtonElement>(".repo-item")[index]?.focus();
}
</script>
<template>
  <section class="catalog">
    <form class="lookup" @submit.prevent="search" autocomplete="off">
      <div class="query">
        <button
          type="button"
          class="primary download"
          :disabled="!selected || transferBusy"
          @click="openTags(selected)"
        >
          <ArrowDownToLine />下载
        </button>
        <ChoiceMenu
          v-model="source"
          :items="sources"
          label="镜像来源"
          class="sources"
        />
        <button
          type="button"
          title="仓库连接"
          aria-label="仓库连接"
          class="route"
          :aria-expanded="connectionOpen"
          @click="connectionOpen = !connectionOpen"
        >
          <Settings2 /><span>{{ routeLabel }}</span>
        </button>
        <div class="search query-field">
          <Search /><input
            v-model="term"
            :placeholder="
              isPrivate ? '镜像路径，如 team/app' : '搜索镜像或输入仓库路径'
            "
            :aria-label="isPrivate ? '私有镜像路径' : '搜索镜像仓库'"
            :maxlength="isPrivate ? 255 : 220"
            :required="!isPrivate"
          /><button
            v-if="term"
            type="button"
            title="清空搜索"
            @click="clearSearch"
          >
            <X />
          </button>
        </div>
        <button
          class="search-action"
          :disabled="
            (!isPrivate && !term.trim()) ||
            (transferBusy && !!term.trim() && (isPrivate || term.includes('/')))
          "
        >
          {{ isPrivate ? (term.trim() ? "查询标签" : "浏览目录") : "搜索" }}
        </button>
      </div>
      <div
        class="route-settings"
        v-show="connectionOpen"
        @invalid.capture="connectionOpen = true"
      >
        <PullConnection ref="connection" v-model="proxy" label="仓库连接" />
      </div>
    </form>
    <div v-if="accountError" class="notice" role="alert">
      {{ accountError }}<button @click="refreshHosts">刷新登录列表</button>
    </div>
    <small v-if="store.data?.RegistryAuth && !store.data.PrivateCatalog"
      >浏览私有仓库需要将本机管理服务更新到 0.6.5 或更高版本。</small
    >
    <div v-if="busy" class="empty" role="status">
      <LoaderCircle class="spin" />{{
        isPrivate ? "正在读取私有目录…" : "正在搜索仓库…"
      }}<button @click="cancel">取消查询</button>
    </div>
    <div v-else-if="error" class="notice" role="alert">
      <span class="grow">{{ error }}</span><button
        v-if="store.data?.ProxyProfiles"
        @click="inspectConnection"
      >
        检查代理
      </button>
      <button @click="load(page)">重试</button>
    </div>
    <template v-else-if="results">
      <div class="results" ref="list" aria-label="镜像搜索结果">
        <button
          v-for="(item, index) in visible"
          :key="item.Name"
          type="button"
          class="repo-item"
          :aria-label="item.Name"
          :aria-pressed="selected === item.Name"
          @click="selected = item.Name"
          @dblclick="openTags(item.Name)"
          @keydown.enter.prevent="openTags(item.Name)"
          @keydown.down.prevent="move(index + 1)"
          @keydown.up.prevent="move(index - 1)"
        >
          <span class="name">
            <strong>{{ item.Name }}</strong>
            <BadgeCheck
              v-if="item.Official"
              class="official"
              aria-label="官方镜像"
            />
            <small v-if="source === 'docker.io'" :title="item.Stars + ' 星标'">
              <Star />{{ count.format(item.Stars) }}
            </small>
          </span>
          <span
            v-if="item.Description"
            class="description"
            :title="item.Description"
            >{{ item.Description }}</span
          >
          <small v-if="source === 'docker.io'" class="pulls"
            ><ArrowDownToLine />{{ count.format(item.Pulls) }} 次拉取</small
          >
        </button>
        <p v-if="!visible.length" class="empty">
          {{
            filter
              ? "本页没有匹配结果"
              : isPrivate
                ? "未列出镜像，可直接输入镜像路径。"
                : "未找到镜像，请更换关键词或来源。"
          }}
        </p>
      </div>
      <div class="pager">
        <input
          v-if="isPrivate"
          type="search"
          v-model="filter"
          aria-label="筛选本页镜像"
          placeholder="筛选本页镜像"
          @input="selected = ''"
        />
        <span class="grow"></span>
        <button title="上一页" :disabled="page === 1" @click="load(page - 1)">
          <ChevronLeft />
        </button>
        <span>第 {{ page }} 页</span>
        <button title="下一页" :disabled="!hasNext" @click="load(page + 1)">
          <ChevronRight />
        </button>
        <button title="刷新当前页" @click="load(page)"><RefreshCw /></button>
      </div>
    </template>
    <div v-else-if="!isPrivate" class="discovery">
      <span class="globe"><Globe /></span>
      <h2>搜索公开镜像</h2>
      <p>输入命名空间/镜像名可直接选择标签</p>
      <div class="examples">
        <button
          v-for="example in ['nginx', 'busybox', 'redis']"
          :key="example"
          @click="
            term = example;
            search();
          "
        >
          <Search />{{ example }}
        </button>
      </div>
    </div>
    <button v-else @click="load(page)">重新查询</button>
    <RegistryTags
      v-if="choosing"
      :host="host"
      :repo="choosing"
      :is-private="isPrivate"
      :proxy="proxy"
      :transfer-busy="transferBusy"
      @close="choosing = ''"
      :download="props.download"
    />
  </section>
</template>
<style scoped>
.catalog {
  display: flex;
  flex-direction: column;
  min-width: 0;
  margin-top: 12px;
  container-type: inline-size;
  border: 1px solid var(--line);
  background: var(--surface);
  border-radius: var(--radius);
}
.lookup {
  display: grid;
  gap: 12px;
  width: 100%;
  padding: 12px;
  box-shadow: none;
  max-height: none;
  min-width: 0;
  border-radius: var(--radius);
}
.query {
  min-width: 0;
  display: grid;
  grid-template-columns: auto minmax(128px, 19%) auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
}
.download {
  padding-inline: 18px;
}
.query > button,
.query .search input,
.sources :deep(.trigger) {
  height: 36px;
}
.query-field {
  min-width: 0;
  width: 100%;
  max-width: 380px;
  margin-left: auto;
}
.query .search input {
  width: 100%;
  padding-right: 34px;
}
.query-field button {
  position: absolute;
  right: 5px;
  top: 50%;
  transform: translateY(-50%);
  background: transparent;
  min-height: 0;
  padding: 4px;
  border: 0;
}
.query-field button svg {
  position: static;
  width: 15px;
  height: 15px;
}
.route {
  font-size: 13px;
  max-width: 145px;
}
.route span {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.route[aria-expanded="true"] {
  color: var(--blue);
  background: var(--tint);
  border-color: transparent;
}
.route-settings {
  padding-top: 10px;
  border-top: 1px solid var(--line);
}
.route-settings :deep(.connection) {
  max-width: 460px;
  min-width: 0;
}
.discovery,
.globe,
.examples,
.name,
.name small,
.pager,
.pulls {
  display: flex;
  align-items: center;
  gap: 8px;
}
.discovery {
  flex-direction: column;
  justify-content: center;
  text-align: center;
  min-height: min(60vh, 410px);
  padding: 32px 12px;
  border-top: 1px solid var(--line);
}
.globe {
  justify-content: center;
  width: 58px;
  height: 58px;
  border-radius: 18px;
  background: var(--tint);
  color: var(--blue);
  margin-bottom: 8px;
}
.globe svg {
  width: 28px;
  height: 28px;
  stroke-width: 1.6;
}
.discovery p {
  font-size: 13px;
  color: var(--muted);
}
.examples {
  margin-top: 8px;
  flex-wrap: wrap;
  justify-content: center;
}
.examples button {
  font-size: 13px;
  border-radius: 20px;
  gap: 6px;
  padding: 6px 12px;
}
.examples svg,
.name small svg,
.pulls svg {
  width: 14px;
  height: 14px;
}
.results {
  border-block: 1px solid var(--line);
  max-height: max(220px, calc(100dvh - 231px));
  overflow: auto;
}
.repo-item {
  display: grid;
  width: 100%;
  grid-template-columns: minmax(0, 1fr) auto;
  text-align: left;
  border: none;
  border-radius: 0;
  padding: 11px 16px;
  gap: 3px 10px;
  background: transparent;
  white-space: normal;
}
.repo-item + .repo-item {
  border-top: 1px solid var(--line);
}
.repo-item:hover {
  background: var(--surface-hover);
}
.repo-item:focus-visible {
  outline-offset: -2px;
}
.repo-item[aria-pressed="true"] {
  box-shadow: inset 3px 0 var(--blue);
  background: var(--tint);
  color: var(--blue);
}
.name {
  min-width: 0;
  flex-wrap: wrap;
}
.name strong {
  overflow-wrap: anywhere;
}
.name small,
.pulls {
  gap: 4px;
}
.name small svg {
  color: #e2a028;
  fill: currentColor;
}
.official {
  color: var(--blue);
  width: 16px;
  height: 16px;
}
.description {
  grid-column: 1;
  color: var(--muted);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  font-size: 13px;
}
.pulls {
  grid-column: 2;
  grid-row: 1 / span 2;
  white-space: nowrap;
}
.pager {
  padding: 9px 12px;
  font-size: 13px;
  white-space: nowrap;
  color: var(--muted);
}
.pager input {
  max-width: 230px;
  width: 100%;
  font-size: 13px;
}
.pager button {
  padding: 5px;
}
.catalog > .notice {
  flex-wrap: wrap;
  margin: 0 12px 12px;
  overflow-wrap: anywhere;
}
.catalog > small {
  margin: 0 12px 12px;
}
@container (max-width:720px) {
  .route span {
    display: none;
  }
  .route {
    padding: 8px;
  }
  .query .search input {
    font-size: 13px;
  }
}
@container (max-width:600px) {
  .query {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }
  .query-field {
    grid-column: 1 / span 2;
    max-width: none;
  }
  .route {
    justify-self: end;
  }
  .lookup {
    padding: 9px;
  }
  .pager {
    gap: 5px;
  }
}
@container (max-width:400px) {
  .pulls {
    display: none;
  }
  .download {
    padding-inline: 11px;
  }
  .pager {
    flex-wrap: wrap;
  }
  .pager input {
    max-width: none;
  }
}
</style>
