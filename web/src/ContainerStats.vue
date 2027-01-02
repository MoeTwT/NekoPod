<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from "vue";
import { RefreshCw } from "@lucide/vue";
import { call, containerState, useEngine, type Row } from "./store";
import ChoiceMenu from "./ChoiceMenu.vue";
const Trend = defineAsyncComponent(() => import("./ContainerTrend.vue"));
const store = useEngine();
const props = defineProps<{ rows: Row[] }>();
const options = computed(() =>
  props.rows.map((row) => ({
    value: row.Id,
    label: row.Service || row.Names?.[0] || row.Name || row.Id.slice(0, 12),
    hint: containerState(row.State),
  })),
);
const selected = ref("");
const current = computed(() =>
  props.rows.find((row) => row.Id === selected.value),
);
watch(
  () => props.rows,
  (rows) => {
    if (!current.value)
      selected.value =
        (rows.find((row) => row.State === "running") || rows[0])?.Id || "";
  },
  { immediate: true },
);

type Sample = {
  time: number;
  cpu: number | null;
  memory: number | null;
  usage: string;
  network: string;
  disk: string;
  processes: string;
};
const history = ref<Sample[]>([]),
  last = computed(() => history.value.at(-1));
const pending = ref(false),
  error = ref("");
let timer = 0,
  request: AbortController | undefined;
function percent(value: unknown) {
  const number = String(value).trim().replace(/%$/, "");
  return number && Number.isFinite(+number) && +number >= 0 ? +number : null;
}
function display(value: unknown) {
  return (typeof value === "string" && value) || typeof value === "number"
    ? String(value)
    : "—";
}
// Podman stats --format=json returns a JSON array inside the command output.
// A missing sensor ("--") must not be charted as zero.
function parse(raw: unknown): Sample {
  const rows = typeof raw === "string" ? JSON.parse(raw) : raw;
  const row = Array.isArray(rows) ? rows[0] : rows;
  if (
    !row ||
    typeof row !== "object" ||
    !("cpu_percent" in row || "mem_usage" in row || "mem_percent" in row)
  )
    throw Error("未收到容器统计数据");
  return {
    time: Date.now(),
    cpu: percent(row.cpu_percent),
    memory: percent(row.mem_percent),
    usage: display(row.mem_usage),
    network: display(row.net_io ?? row.netio),
    disk: display(row.block_io ?? row.blockio),
    processes: display(row.pids),
  };
}
function stop() {
  clearTimeout(timer);
  request?.abort();
  pending.value = false;
}
async function sample() {
  clearTimeout(timer);
  if (
    !current.value ||
    current.value.State !== "running" ||
    !store.shown ||
    document.hidden ||
    pending.value
  )
    return;
  const controller = (request = new AbortController());
  pending.value = true;
  try {
    const raw = await call(
      { Action: "stats", Target: current.value.Id },
      controller.signal,
    );
    if (controller.signal.aborted) return;
    const next = parse(raw);
    history.value = [...history.value.slice(-59), next];
    error.value = "";
  } catch (e) {
    if (!controller.signal.aborted)
      error.value =
        e instanceof SyntaxError
          ? "统计数据格式无法识别"
          : (e as Error).message;
  } finally {
    if (!controller.signal.aborted) {
      pending.value = false;
      if (!error.value) timer = window.setTimeout(sample, 5000);
    }
  }
}
watch(
  [selected, () => current.value?.State],
  () => {
    stop();
    error.value = "";
    history.value = [];
    sample();
  },
  { immediate: true },
);
function visibility() {
  if (!store.shown || document.hidden) stop();
  else sample();
}
watch(() => store.shown, visibility);
onMounted(() => document.addEventListener("visibilitychange", visibility));
onBeforeUnmount(() => {
  stop();
  document.removeEventListener("visibilitychange", visibility);
});
</script>
<template>
  <section class="container-metrics" aria-label="资源统计">
    <div v-if="rows.length" class="stats-tools">
      <ChoiceMenu
        v-if="rows.length > 1"
        class="select-service"
        v-model="selected"
        label="选择容器"
        :items="options"
      />
      <small v-if="last"
        >更新于 {{ new Date(last.time).toLocaleTimeString() }}</small
      >
      <button
        v-if="current?.State === 'running'"
        type="button"
        :disabled="pending"
        title="刷新统计数据"
        @click="sample"
      >
        <RefreshCw />刷新
      </button>
    </div>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="current?.State !== 'running'" class="muted">
      {{ current ? "容器运行后可查看统计数据" : "暂无容器" }}
    </p>
    <p class="muted" role="status" v-else-if="pending && !last">
      正在读取统计数据…
    </p>
    <template v-if="last">
      <div class="graphs">
        <div v-for="key in ['cpu', 'memory'] as const" :key="key" class="graph">
          <h3>
            {{ key === "cpu" ? "CPU 使用率" : "内存使用率" }}
            <strong :class="key">{{
              last[key] === null ? "—" : last[key] + "%"
            }}</strong>
          </h3>
          <Trend
            v-if="history.some((point) => point[key] !== null)"
            :metric="key"
            :points="history.map((point) => [point.time, point[key]])"
          />
          <p v-else class="muted">未提供使用率</p>
        </div>
      </div>
      <dl>
        <dt>内存使用 / 上限</dt>
        <dd>{{ last.usage }}</dd>
        <dt>网络接收 / 发送</dt>
        <dd>{{ last.network }}</dd>
        <dt>磁盘读取 / 写入</dt>
        <dd>{{ last.disk }}</dd>
        <dt>进程数</dt>
        <dd>{{ last.processes }}</dd>
      </dl>
    </template>
  </section>
</template>
<style scoped>
.container-metrics {
  min-width: 0;
}
.stats-tools,
h3 {
  display: flex;
  align-items: center;
  gap: 12px;
}
.stats-tools {
  flex-wrap: wrap;
  margin: 16px 0;
}
.select-service {
  width: min(245px, 100%);
}
.stats-tools button {
  margin-left: auto;
  min-height: 34px;
  font-size: 13px;
}
.muted {
  padding: 40px 0;
  text-align: center;
  color: var(--muted);
  font-size: 13px;
}
.graphs {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(320px, 100%), 1fr));
  gap: 24px;
  padding: 12px 0 20px;
  border-bottom: 1px solid var(--line);
}
.graph {
  min-width: 0;
}
h3 {
  font-size: 14px;
  margin: 0 0 8px;
}
strong {
  font-size: 17px;
  color: var(--blue);
}
strong.memory {
  color: var(--good);
}
dl {
  display: grid;
  grid-template-columns: 130px minmax(0, 1fr);
  gap: 14px;
  margin: 20px 0;
  font-size: 13px;
}
dt {
  color: var(--muted);
}
dd {
  margin: 0;
  overflow-wrap: anywhere;
}
</style>
