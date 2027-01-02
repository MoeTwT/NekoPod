<script setup lang="ts">
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from "vue";
import { Download, RefreshCw, Search } from "@lucide/vue";
import { call, useEngine, type Row } from "./store";
const store = useEngine();
const props = defineProps<{ row: Row }>();
const list = ref<HTMLElement>();
const query = ref(""),
  output = ref(""),
  error = ref(""),
  pending = ref(false),
  auto = ref(false);
let request: AbortController | undefined,
  timer = 0;
const lines = computed(() =>
  output.value
    ? output.value.split(/\r?\n/).map((raw) => {
        const match =
          /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2}))\s/.exec(
            raw,
          );
        const date = match && new Date(match[1]);
        return date && Number.isFinite(date.getTime())
          ? {
              raw,
              time: date.toLocaleString(),
              message: raw.slice(match![0].length),
            }
          : { raw, time: "", message: raw };
      })
    : [],
);
const filtered = computed(() => {
  const value = query.value.trim().toLowerCase();
  return value
    ? lines.value.filter(
        (line) =>
          line.raw.toLowerCase().includes(value) || line.time.includes(value),
      )
    : lines.value;
});
const timed = computed(() => lines.value.some((line) => line.time));
function schedule() {
  clearTimeout(timer);
  if (auto.value && store.shown && !document.hidden && !pending.value)
    timer = window.setTimeout(load, 4000);
}
async function load() {
  if (pending.value) return;
  clearTimeout(timer);
  const current = (request = new AbortController());
  pending.value = true;
  try {
    const result = await call(
      { Action: "logs", Target: props.row.Id },
      current.signal,
    );
    if (current.signal.aborted) return;
    if (typeof result !== "string") throw Error("日志格式无法识别");
    const el = list.value;
    const atBottom =
      el && el.scrollHeight - el.clientHeight - el.scrollTop < 36;
    output.value = result;
    if (atBottom && !query.value.trim()) {
      await nextTick();
      el.scrollTop = el.scrollHeight;
    }
    error.value = "";
  } catch (e) {
    if (current.signal.aborted) return;
    error.value = (e as Error).message;
    auto.value = false;
  } finally {
    if (!current.signal.aborted) {
      pending.value = false;
      schedule();
    }
  }
}
function save() {
  const url = URL.createObjectURL(
    new Blob([filtered.value.map((line) => line.raw).join("\n") + "\n"], {
      type: "text/plain;charset=utf-8",
    }),
  );
  const a = document.createElement("a");
  a.href = url;
  a.download = "container-" + props.row.Id.slice(0, 12) + ".log";
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
function visible() {
  if (auto.value && store.shown && !document.hidden) load();
  else schedule();
}
watch([auto, () => store.shown], visible);
onMounted(() => {
  load();
  document.addEventListener("visibilitychange", visible);
});
onBeforeUnmount(() => {
  clearTimeout(timer);
  request?.abort();
  document.removeEventListener("visibilitychange", visible);
});
</script>
<template>
  <div class="log-tools">
    <button type="button" @click="save" :disabled="!filtered.length">
      <Download />{{ query.trim() ? "导出筛选结果" : "导出" }}
    </button>
    <button type="button" @click="load" :disabled="pending" title="刷新日志">
      <RefreshCw />刷新
    </button>
    <label class="check"
      ><input type="checkbox" v-model="auto" />自动刷新</label
    >
    <label class="find"
      ><Search /><input
        type="search"
        placeholder="搜索日志"
        aria-label="搜索日志"
        v-model="query"
    /></label>
  </div>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <div class="log-list" ref="list" :aria-busy="pending">
    <table aria-label="容器日志">
      <thead>
        <tr>
          <th v-if="timed">时间</th>
          <th>内容</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(line, i) in filtered" :key="i">
          <td v-if="timed" :title="line.time">{{ line.time || "—" }}</td>
          <td>{{ line.message }}</td>
        </tr>
      </tbody>
    </table>
    <p v-if="!filtered.length && !error" role="status">
      {{
        pending ? "正在读取日志…" : lines.length ? "没有匹配的日志" : "暂无日志"
      }}
    </p>
  </div>
  <small v-if="lines.length"
    >{{ query.trim() ? "匹配 " + filtered.length + " 行 · " : "" }}最近
    {{ lines.length }} 行</small
  >
</template>
<style scoped>
.log-tools,
.find,
.check {
  display: flex;
  align-items: center;
  gap: 8px;
}
.log-tools {
  margin: 16px 0;
  flex-wrap: wrap;
  font-size: 13px;
}
.log-tools button,
.find {
  font-size: 13px;
  min-height: 34px;
}
.check {
  gap: 4px;
  color: var(--muted);
}
.find {
  margin-left: auto;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--bg);
  color: var(--muted);
  padding: 0 9px;
  max-width: 100%;
}
.find input {
  width: 168px;
  border: 0;
  padding: 4px 0;
  outline: none;
  background: none;
  color: var(--fg);
  font-size: 13px;
}
.find:focus-within {
  border-color: var(--blue);
}
.log-list {
  overflow: auto;
  max-height: calc(100dvh - 242px);
  min-height: 110px;
  border-block: 1px solid var(--line);
  margin-bottom: 8px;
}
table {
  min-width: 0;
}
th {
  position: sticky;
  top: 0;
  z-index: 1;
}
th:first-child:not(:last-child) {
  width: 175px;
}
th:last-child {
  width: auto;
}
td {
  padding: 8px 10px;
  vertical-align: top;
  color: var(--muted);
  font-size: 12px;
}
td:last-child {
  font:
    13px/1.6 ui-monospace,
    monospace;
  color: var(--fg);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
}
tr:last-child td {
  border-bottom: 0;
}
.log-list p {
  font-size: 13px;
  text-align: center;
  color: var(--muted);
  padding: 22px 0;
}
.error {
  margin: 8px 0;
}
@media (max-width: 760px) {
  .find {
    margin-left: 0;
    flex: 1;
    min-width: 145px;
  }
  .find input {
    width: 100%;
  }
  th:first-child:not(:last-child) {
    width: 108px;
  }
  td:first-child {
    white-space: normal;
    overflow-wrap: anywhere;
  }
}
</style>
