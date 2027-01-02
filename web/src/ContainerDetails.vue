<script setup lang="ts">
import { ref, watch, useId, onBeforeUnmount } from "vue";
import { Box, ArrowRight, ChevronLeft, RefreshCw } from "@lucide/vue";
import PublishedPorts from "./PublishedPorts.vue";
import ContainerStats from "./ContainerStats.vue";
import ContainerLogs from "./ContainerLogs.vue";
import { call, containerState, type Row, type ShareMount } from "./store";

const tabs = { general: "常规", stats: "统计数据", logs: "日志" };
type Tab = keyof typeof tabs;
const props = defineProps<{ row: Row; initialTab?: Tab }>();
const emit = defineEmits<{ close: [] }>();
const id = useId(),
  tab = ref<Tab>("general");
const data = ref<{
  StartedAt: string;
  Restart: string;
  Mounts?: ShareMount[];
}>();
const error = ref(""),
  loading = ref(false);
let pending: AbortController | undefined;
async function load() {
  pending?.abort();
  const request = (pending = new AbortController());
  loading.value = true;
  error.value = "";
  try {
    const result = await call(
      { Action: "container-details", Target: props.row.Id },
      request.signal,
    );
    if (!request.signal.aborted) data.value = result;
  } catch (e) {
    if (!request.signal.aborted) error.value = (e as Error).message;
  } finally {
    if (!request.signal.aborted) loading.value = false;
  }
}
watch(
  [() => props.row.Id, () => props.initialTab],
  () => {
    tab.value = props.initialTab || "general";
    data.value = undefined;
  },
  { immediate: true },
);
watch(
  [() => props.row.Id, () => props.row.State, tab],
  () => {
    pending?.abort();
    if (tab.value === "general") load();
  },
  { immediate: true },
);
onBeforeUnmount(() => pending?.abort());
function switchTab(e: KeyboardEvent) {
  const items = Object.keys(tabs) as Tab[],
    i = items.indexOf(tab.value);
  const next = {
    ArrowLeft: (i + items.length - 1) % items.length,
    ArrowRight: (i + 1) % items.length,
    Home: 0,
    End: items.length - 1,
  }[e.key];
  if (next === undefined) return;
  e.preventDefault();
  tab.value = items[next];
  document.getElementById(id + "-" + tab.value)?.focus();
}
</script>
<template>
  <section aria-label="容器详情" class="container-details">
    <header>
      <button
        class="back"
        type="button"
        title="关闭详情"
        aria-label="返回上一页"
        @click="emit('close')"
      >
        <ChevronLeft />
      </button>
      <div class="symbol"><Box /></div>
      <div class="identity">
        <h2 :title="row.Names?.join('、') || row.Name">
          {{ row.Names?.join("、") || row.Name || row.Id.slice(0, 12) }}
        </h2>
        <small :title="row.Image">{{ row.Image }}</small>
      </div>
      <span class="status" :class="row.State">{{
        containerState(row.State)
      }}</span>
      <div class="commands" v-if="$slots.actions"><slot name="actions" /></div>
    </header>
    <div class="tabs" role="tablist" aria-label="容器详情" @keydown="switchTab">
      <button
        v-for="(label, key) in tabs"
        :key="key"
        :id="id + '-' + key"
        type="button"
        role="tab"
        :aria-controls="id"
        :aria-selected="tab === key"
        :tabindex="tab === key ? 0 : -1"
        @click="tab = key"
      >
        {{ label }}
      </button>
    </div>
    <div role="tabpanel" :id="id" :aria-labelledby="id + '-' + tab">
      <ContainerStats v-if="tab === 'stats'" :rows="[row]" />
      <ContainerLogs v-else-if="tab === 'logs'" :key="row.Id" :row="row" />
      <template v-else>
        <div class="heading">
          <h3>容器信息</h3>
          <button
            type="button"
            title="刷新容器信息"
            :disabled="loading"
            @click="load"
          >
            <RefreshCw />刷新
          </button>
        </div>
        <dl>
          <dt>容器 ID</dt>
          <dd>
            <code>{{ row.Id }}</code>
          </dd>
          <template v-if="row.Status"
            ><dt>运行状态</dt>
            <dd>{{ row.Status }}</dd></template
          >
          <template v-if="row.Service"
            ><dt>项目服务</dt>
            <dd>{{ row.Service }}</dd></template
          >
          <template v-if="row.PodName"
            ><dt>所属 Pod</dt>
            <dd>{{ row.PodName }}</dd></template
          >
          <template v-if="data">
            <dt>重启策略</dt>
            <dd>{{ data.Restart || "未设置" }}</dd>
            <template
              v-if="data.StartedAt && !data.StartedAt.startsWith('0001')"
            >
              <dt>启动时间</dt>
              <dd>{{ new Date(data.StartedAt).toLocaleString() }}</dd>
            </template>
          </template>
          <dt>网络</dt>
          <dd>{{ row.Networks?.join("、") || "—" }}</dd>
          <dt>端口映射</dt>
          <dd><PublishedPorts :row="row" detail /></dd>
        </dl>
        <p v-if="error" role="alert" class="error">{{ error }}</p>
        <p v-else-if="!data" role="status">正在读取容器配置…</p>
        <div v-if="data" class="mounts">
          <h3>目录与卷</h3>
          <div class="mapping" v-for="m in data.Mounts" :key="m.Target">
            <code>{{ m.Source }}</code><ArrowRight /><code>{{ m.Target }}</code>
            <small :class="{ writable: m.Writable }">{{
              m.Writable ? "读写" : "只读"
            }}</small>
          </div>
          <small v-if="!data.Mounts?.length">无挂载</small>
        </div>
      </template>
    </div>
  </section>
</template>
<style scoped>
.container-details {
  min-width: 0;
  overflow-wrap: anywhere;
}
header,
.symbol,
.commands,
.tabs,
.heading,
.mapping {
  display: flex;
  align-items: center;
  gap: 10px;
}
.commands {
  gap: 6px;
}
header {
  min-height: 72px;
  padding: 12px 0;
}
.back {
  border: none;
  background: transparent;
  padding: 6px 2px;
  color: var(--muted);
}
.back svg {
  width: 22px;
  height: 22px;
}
.symbol {
  width: 42px;
  height: 42px;
  flex: none;
  border-radius: 50%;
  justify-content: center;
  background: var(--tint);
  color: var(--blue);
}
.symbol svg {
  width: 25px;
  height: 25px;
}
.identity {
  flex: 1;
  min-width: 0;
}
.identity small {
  display: block;
  margin-top: 3px;
  user-select: text;
  font-size: 13px;
}
.identity h2,
.identity small {
  text-overflow: ellipsis;
  overflow: hidden;
  white-space: nowrap;
}
.status {
  white-space: nowrap;
}
.commands :deep(button),
.heading button {
  min-height: 34px;
  font-size: 13px;
}
.tabs {
  gap: 0;
  border-bottom: 1px solid var(--line);
}
.tabs button {
  height: 46px;
  background: none;
  border: none;
  border-bottom: 2px solid transparent;
  border-radius: 0;
  padding: 0 16px;
  margin-bottom: -1px;
  font-weight: 500;
}
.tabs button:hover,
.tabs button[aria-selected="true"] {
  color: var(--blue);
}
.tabs button[aria-selected="true"] {
  border-color: var(--blue);
  font-weight: 600;
}
.heading {
  justify-content: space-between;
  margin: 16px 0;
}
h3 {
  font-size: 14px;
  margin: 0;
}
dl {
  display: grid;
  grid-template-columns: 112px minmax(0, 1fr);
  gap: 13px 20px;
  margin: 0;
  align-items: baseline;
}
dt {
  font-size: 13px;
  color: var(--muted);
}
dd {
  margin: 0;
}
code {
  font:
    13px/1.6 ui-monospace,
    monospace;
  user-select: text;
}
.mounts {
  margin-top: 22px;
  border-top: 1px solid var(--line);
  padding-top: 16px;
}
.mounts h3 {
  margin-bottom: 10px;
}
.mapping {
  flex-wrap: wrap;
  padding: 7px 0;
}
.mapping svg {
  color: var(--muted);
  width: 15px;
}
.mapping small {
  padding: 2px 7px;
  background: var(--nav);
  border-radius: 5px;
}
.mapping .writable {
  color: var(--warn);
  background: var(--warnbg);
}
p {
  margin-top: 12px;
  font-size: 13px;
}
@media (max-width: 650px) {
  .symbol {
    display: none;
  }
  .tabs button {
    font-size: 13px;
  }
  header {
    flex-wrap: wrap;
    gap: 7px;
  }
  .identity {
    min-width: 110px;
  }
  .commands {
    margin-left: auto;
  }
  .tabs button {
    padding: 0 9px;
  }
  dl {
    grid-template-columns: 78px minmax(0, 1fr);
    gap: 12px;
  }
}
</style>
