<script setup lang="ts">
import { computed, ref, onMounted, onUnmounted } from "vue";
import {
  Package,
  ArrowLeft,
  ArrowDownToLine,
  ChevronLeft,
  ChevronRight,
  LoaderCircle,
  RefreshCw,
  Tags,
  LockKeyhole,
} from "@lucide/vue";
import { call } from "./store";
type Detail = { Digest: string; Platforms: string[]; Size: number };
type Item = { Name: string; detail?: Detail; error?: string };
type Listing = {
  items: Item[];
  cursors: string[];
  next: string;
  filter: string;
};
const props = defineProps<{ host: string; proxy: string }>();
const emit = defineEmits<{ pull: [string]; clear: [] }>();
const repo = ref("");
const directory = ref<Listing>(),
  tags = ref<Listing>();
const page = computed(() => (repo.value ? tags.value : directory.value));
const visible = computed(
  () =>
    page.value?.items.filter((i) =>
      i.Name.toLowerCase().includes(page.value!.filter.trim().toLowerCase()),
    ) || [],
);
const busy = ref(false),
  pending = ref(""),
  error = ref("");
let controller: AbortController | undefined;
let retryCursors: string[] = [];
function cancel() {
  controller?.abort();
  controller = undefined;
  pending.value = "";
  busy.value = false;
}
onUnmounted(cancel);
function back() {
  cancel();
  error.value = "";
  repo.value = "";
  tags.value = undefined;
  emit("clear");
  if (!directory.value) catalog();
}
function catalog() {
  repo.value = "";
  tags.value = undefined;
  directory.value = undefined;
  emit("clear");
  load([]);
}
function lookup(path: string) {
  const name = path.startsWith(props.host + "/")
    ? path.slice(props.host.length + 1)
    : path;
  if (!name) return;
  repo.value = name;
  tags.value = undefined;
  load([]);
}
onMounted(catalog);
defineExpose({ lookup, catalog });
async function load(cursors: string[]) {
  cancel();
  const request = new AbortController();
  controller = request;
  busy.value = true;
  error.value = "";
  retryCursors = cursors;
  const name = repo.value;
  try {
    const data = await call(
      {
        Action: name ? "registry-private-tags" : "registry-catalog",
        Registry: props.host,
        Target: name,
        Cursor: cursors.at(-1) || "",
        Proxy: props.proxy,
      },
      request.signal,
    );
    if (request.signal.aborted) return;
    const result = {
      cursors,
      items: name ? data.Tags : data.Repositories,
      next: data.Next,
      filter: "",
    };
    if (name) tags.value = result;
    else directory.value = result;
  } catch (e) {
    if (!request.signal.aborted) error.value = (e as Error).message;
  } finally {
    if (!request.signal.aborted) busy.value = false;
  }
}
async function detail(item: Item) {
  cancel();
  const request = new AbortController();
  controller = request;
  pending.value = item.Name;
  item.error = "";
  try {
    const result = await call(
      {
        Action: "registry-manifest",
        Registry: props.host,
        Target: repo.value,
        Tag: item.Name,
        Proxy: props.proxy,
      },
      request.signal,
    );
    if (!request.signal.aborted) item.detail = result;
  } catch (e) {
    if (!request.signal.aborted) item.error = (e as Error).message;
  } finally {
    if (!request.signal.aborted) pending.value = "";
  }
}
function pull(suffix: string) {
  emit("pull", props.host + "/" + repo.value + suffix);
}
</script>
<template>
  <div class="bar address">
    <button v-if="repo" @click="back"><ArrowLeft />返回目录</button>
    <LockKeyhole v-else />
    <strong>{{ host }}{{ repo ? "/" + repo : "" }}</strong>
    <button
      title="刷新当前页"
      :disabled="busy"
      @click="load(page?.cursors || [])"
    >
      <RefreshCw />
    </button>
  </div>
  <div v-if="busy" role="status" class="empty">
    <LoaderCircle class="spin" />{{
      repo ? "正在读取标签…" : "正在读取私有目录…"
    }}<button @click="cancel">取消查询</button>
  </div>
  <div v-else-if="error" class="notice" role="alert">
    {{ error }}<button @click="load(retryCursors)">重试</button>
  </div>
  <template v-else-if="page">
    <div class="bar pager">
      <small>{{ repo ? "镜像标签" : "镜像目录" }}</small>
      <input
        type="search"
        v-model="page.filter"
        :aria-label="repo ? '筛选本页标签' : '筛选本页镜像'"
        :placeholder="repo ? '筛选本页标签' : '筛选本页镜像'"
      />
      <button
        title="上一页"
        :disabled="!page.cursors.length"
        @click="load(page.cursors.slice(0, -1))"
      >
        <ChevronLeft />
      </button>
      <span>第 {{ page.cursors.length + 1 }} 页</span>
      <button
        title="下一页"
        :disabled="!page.next || page.cursors.includes(page.next)"
        @click="load([...page.cursors, page.next])"
      >
        <ChevronRight />
      </button>
    </div>
    <div class="entries">
      <div v-for="item in visible" :key="item.Name" class="bar entry">
        <span class="repo-icon"><Tags v-if="repo" /><Package v-else /></span>
        <div class="name">
          <strong>{{ item.Name }}</strong>
          <template v-if="item.detail">
            <small v-if="item.detail.Platforms.length"
              >Linux · {{ item.detail.Platforms.join(" · ") }}</small
            >
            <small v-if="item.detail.Size > 0"
              >镜像层合计
              {{ (item.detail.Size / 1048576).toFixed(1) }} MiB</small
            >
            <code>{{ item.detail.Digest }}</code>
          </template>
          <small v-if="item.error" class="error" role="alert">{{
            item.error
          }}</small>
        </div>
        <button v-if="!repo" @click="lookup(item.Name)">
          <Tags />查看标签
        </button>
        <template v-else>
          <button v-if="item.detail" @click="pull('@' + item.detail.Digest)">
            按摘要拉取
          </button>
          <button v-else-if="pending === item.Name" @click="cancel">
            <LoaderCircle class="spin" />取消
          </button>
          <button v-else @click="detail(item)" :disabled="!!pending">
            查看摘要
          </button>
          <button @click="pull(':' + item.Name)">
            <ArrowDownToLine />拉取
          </button>
        </template>
      </div>
      <p v-if="!visible.length" class="empty">
        {{
          page.filter
            ? "本页没有匹配结果"
            : repo
              ? "未找到可用标签"
              : "未列出镜像，可输入镜像路径查询标签。"
        }}
      </p>
    </div>
  </template>
  <button v-else @click="load(retryCursors)">重新查询</button>
</template>
<style scoped>
.bar {
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
}
.bar strong,
.name {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.pager {
  font-size: 13px;
}
.pager button {
  padding: 5px;
}
.pager input {
  flex: 1;
  min-width: 0;
  max-width: 290px;
  margin-right: auto;
}
.entries {
  border: 1px solid var(--line);
  border-radius: var(--radius, 12px);
  background: var(--surface, var(--bg));
  max-height: max(230px, calc(100dvh - 295px));
  overflow: auto;
}
.entry {
  padding: 13px 16px;
}
.entry + .entry {
  border-top: 1px solid var(--line);
}
.entry:hover {
  background: var(--surface-hover, var(--nav));
}
.name small,
code {
  display: block;
  margin-top: 4px;
}
code {
  font-size: 12px;
  color: var(--muted);
  user-select: all;
}
@container (max-width: 620px) {
  .entry {
    flex-wrap: wrap;
    padding: 10px;
  }
  .entry .name {
    flex-basis: calc(100% - 48px);
  }
  .pager small {
    display: none;
  }
}

.address {
  padding: 5px 0;
}
.address > svg {
  color: var(--blue);
}
.address button:last-child {
  padding: 6px;
}
.repo-icon {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  flex: none;
  border-radius: 9px;
  color: var(--blue);
  background: var(--tint);
}
.entry button {
  padding: 6px 10px;
  font-size: 13px;
  gap: 6px;
}
.entry {
  gap: 12px;
}
.pager span {
  white-space: nowrap;
}
code {
  overflow-wrap: anywhere;
}
@container (max-width:420px) {
  .address {
    flex-wrap: wrap;
  }
  .address strong {
    flex-basis: 100%;
    order: 3;
  }
  .pager {
    gap: 5px;
  }
}
</style>
