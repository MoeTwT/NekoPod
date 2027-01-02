<script setup lang="ts">
import { computed, ref, onMounted, onUnmounted } from "vue";
import { ChevronRight, Search, ScrollText, RefreshCw } from "@lucide/vue";
import { call, useEngine } from "./store";
import type { Progress } from "./TaskProgress.vue";

const actions: Record<string, string> = {
  "project-save": "保存项目",
  "project-export": "导出配置",
  "project-deploy": "部署项目",
  "project-start": "启动项目",
  "project-stop": "停止项目",
  "project-restart": "重启项目",
  "project-down": "清除项目容器与网络",
  "project-delete": "删除项目",
  "project-purge": "彻底删除项目",
  "project-rollback": "回退项目",
  "image-pull": "拉取镜像",
  "image-push": "推送镜像",
  rmi: "删除镜像",
  create: "创建容器",
  start: "启动容器",
  stop: "停止容器",
  restart: "重启容器",
  pause: "暂停容器",
  unpause: "恢复容器",
  rm: "删除容器",
  "container-rebuild": "重建容器",
  "network-create": "创建网络",
  "network-connect": "加入网络",
  "network-disconnect": "断开网络",
  "network-rm": "删除网络",
  "pod-create": "创建 Pod",
  "pod-start": "启动 Pod",
  "pod-stop": "停止 Pod",
  "pod-rm": "删除 Pod",
  "volume-create": "创建存储卷",
  "volume-rm": "删除存储卷",
};
const states = {
  success: "成功",
  failed: "失败",
  running: "进行中",
  canceled: "已取消",
};
type Entry = {
  ID: string;
  Action: string;
  Target: string;
  Time: number;
  State: keyof typeof states;
  Progress?: Progress;
};
const store = useEngine(),
  entries = ref<Entry[]>([]),
  query = ref(""),
  expanded = ref(""),
  error = ref(""),
  loading = ref(false);
const filtered = computed(() =>
  entries.value.filter((e) =>
    [actions[e.Action], e.Target, states[e.State], ...(e.Progress?.Logs || [])]
      .join(" ")
      .toLowerCase()
      .includes(query.value.trim().toLowerCase()),
  ),
);
const controller = new AbortController();
let timer: number;
async function reload() {
  if (loading.value || !store.data?.TaskHistory) return;
  loading.value = true;
  try {
    entries.value = await call({ Action: "task-history" }, controller.signal);
    error.value = "";
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(() => {
  reload();
  timer = window.setInterval(() => {
    if (!document.hidden && store.shown) reload();
  }, 3000);
});
onUnmounted(() => {
  clearInterval(timer);
  controller.abort();
});
defineExpose({ reload });
</script>
<template>
  <section v-if="!store.data?.TaskHistory" class="empty">
    <ScrollText />请更新本机管理服务后查看操作日志
  </section>
  <section v-else class="resource-panel">
    <div class="tools resource-tools">
      <h2>
        操作记录 <small>{{ filtered.length }}</small>
      </h2>
      <span class="grow" />
      <label class="search"
        ><Search /><input
          type="search"
          v-model="query"
          aria-label="搜索操作日志"
          placeholder="搜索操作、对象或日志"
      /></label>
    </div>
    <p class="error" v-if="error" role="alert">{{ error }}</p>
    <div v-if="filtered.length" class="table">
      <table aria-label="操作记录">
        <thead>
          <tr>
            <th>时间</th>
            <th>操作</th>
            <th>对象</th>
            <th>结果</th>
          </tr>
        </thead>
        <tbody>
          <template v-for="item in filtered" :key="item.ID">
            <tr :class="{ selected: expanded === item.ID }">
              <td>
                {{
                  new Date(item.Time * 1000).toLocaleString(undefined, {
                    hour12: false,
                  })
                }}
              </td>
              <td>
                <button
                  v-if="item.Progress?.Logs?.length"
                  :aria-expanded="expanded === item.ID"
                  @click="expanded = expanded === item.ID ? '' : item.ID"
                >
                  <ChevronRight />{{ actions[item.Action] || item.Action }}
                </button>
                <span v-else class="plain">{{
                  actions[item.Action] || item.Action
                }}</span>
              </td>
              <td :title="item.Target">{{ item.Target || "—" }}</td>
              <td>
                <span class="result" :class="item.State">{{
                  states[item.State]
                }}</span>
              </td>
            </tr>
            <tr v-if="expanded === item.ID">
              <td colspan="4" class="steps">
                <pre>{{ item.Progress?.Logs?.join("\n") }}</pre>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <div v-else-if="!error" class="empty">
      <RefreshCw v-if="loading" class="spin" /><template v-else
        ><ScrollText />
        <h2>{{ query ? "未找到匹配记录" : "暂无操作记录" }}</h2></template
      >
    </div>
  </section>
</template>
<style scoped>
th:first-child {
  width: 185px;
}
th:nth-child(2) {
  width: 185px;
  padding-left: 32px;
}
th:last-child {
  width: 100px;
}
td {
  padding-block: 9px;
  font-size: 13px;
}
td button {
  padding: 2px 0;
  gap: 6px;
  border: none;
  background: none;
  font-size: inherit;
  color: var(--blue);
}
td button[aria-expanded="true"] svg {
  transform: rotate(90deg);
}
td button svg {
  width: 16px;
  height: 16px;
}
.plain {
  padding-left: 22px;
}
.selected,
.steps {
  background: var(--surface-hover);
}
.steps pre {
  max-height: 240px;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--fg);
  background: none;
  font: 13px/1.7 monospace;
  padding: 2px 12px;
  margin: 0;
}
.result {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: var(--muted);
}
.result:before {
  content: "";
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: currentColor;
}
.success {
  color: var(--good);
}
.failed {
  color: var(--danger);
}
.running {
  color: var(--blue);
}
.error {
  margin: 10px 16px;
}
</style>
