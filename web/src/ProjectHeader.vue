<script lang="ts">
export type ProjectTab = "containers" | "stats" | "yaml" | "settings";
</script>
<script setup lang="ts">
import { computed, ref, onMounted, onBeforeUnmount } from "vue";
import {
  ChevronLeft,
  ChevronDown,
  Layers,
  Play,
  Square,
  RotateCw,
  FileCode2,
  History,
  Trash2,
  Eraser,
} from "@lucide/vue";
import type { Row } from "./store";

const props = defineProps<{
  project: {
    Name: string;
    Directory?: string;
    Changed: boolean;
    Deployed: boolean;
    Rollback: boolean;
  };
  rows: Row[];
  panel: string;
  busy: boolean;
  tab: ProjectTab;
  dirty: boolean;
}>();
const emit = defineEmits<{
  back: [];
  tab: [value: ProjectTab];
  action: [value: string];
}>();
const tabs = [
  ["containers", "容器"],
  ["stats", "统计数据"],
  ["yaml", "YAML 配置"],
  ["settings", "设置"],
] as const;
const active = computed(
  () =>
    props.rows.filter(
      (row) => row.State === "running" || row.State === "paused",
    ).length,
);
const status = computed(() => {
  if (!props.project.Deployed) return "草稿";
  if (!props.rows.length) return "无容器";
  if (!active.value) {
    if (props.rows.every((r) => r.State === "stopped" || r.State === "exited"))
      return "已停止";
    if (
      props.rows.every((r) => r.State === "configured" || r.State === "created")
    )
      return "未启动";
    return "无运行中容器";
  }
  if (props.rows.every((r) => r.State === "paused")) return "已暂停";
  const n = props.rows.filter((r) => r.State === "running").length;
  return n === props.rows.length
    ? "运行中"
    : n + " / " + props.rows.length + " 运行中";
});
const menu = ref(false),
  region = ref<HTMLElement>(),
  trigger = ref<HTMLButtonElement>();
function outside(e: Event) {
  if (!region.value?.contains(e.target as Node)) menu.value = false;
}
function dismiss() {
  menu.value = false;
  trigger.value?.focus();
}
function run(action: string) {
  menu.value = false;
  emit("action", action);
}
function select(tab: ProjectTab) {
  menu.value = false;
  emit("tab", tab);
}
function moveTab(event: KeyboardEvent) {
  const i = tabs.findIndex(([id]) => id === props.tab);
  const next = {
    ArrowLeft: (i + tabs.length - 1) % tabs.length,
    ArrowRight: (i + 1) % tabs.length,
    Home: 0,
    End: tabs.length - 1,
  }[event.key];
  if (next === undefined) return;
  event.preventDefault();
  const button = document.getElementById(props.panel + "-" + tabs[next][0]);
  button?.focus();
  button?.click();
}
onMounted(() => {
  document.addEventListener("pointerdown", outside);
  document.addEventListener("focusin", outside);
});
onBeforeUnmount(() => {
  document.removeEventListener("pointerdown", outside);
  document.removeEventListener("focusin", outside);
});
</script>
<template>
  <div class="project-head">
    <button type="button" class="return" title="全部项目" @click="emit('back')">
      <ChevronLeft />
    </button>
    <span class="symbol"><Layers /></span>
    <div class="identity">
      <div class="name">
        <h2 :title="project.Name">{{ project.Name }}</h2>
        <span class="status" :class="{ running: active > 0 }">{{
          status
        }}</span>
        <small
          v-if="dirty || (project.Deployed && project.Changed)"
          class="changed"
          >{{ dirty ? "未保存" : "有未部署的改动" }}</small
        >
      </div>
      <small v-if="project.Directory" class="path" :title="project.Directory">{{
        project.Directory
      }}</small>
    </div>
    <div class="buttons">
      <button
        v-if="project.Deployed"
        type="button"
        :disabled="busy || dirty"
        @click="run(active ? 'stop' : 'start')"
      >
        <Square v-if="active" /><Play v-else />{{ active ? "停止" : "启动" }}
      </button>
      <button
        v-else-if="tab !== 'yaml'"
        type="button"
        :disabled="busy"
        @click="select('yaml')"
      >
        <FileCode2 />编辑与部署
      </button>
      <div class="actions" ref="region" @keydown.esc.stop.prevent="dismiss">
        <button
          type="button"
          ref="trigger"
          :aria-expanded="menu"
          :disabled="busy"
          @click="menu = !menu"
        >
          操作<ChevronDown />
        </button>
        <div class="menu" v-if="menu" aria-label="项目操作">
          <button type="button" @click="select('yaml')">
            <FileCode2 />编辑与部署
          </button>
          <button
            type="button"
            v-if="project.Deployed && active > 0 && active < rows.length"
            :disabled="dirty"
            @click="run('start')"
          >
            <Play />启动
          </button>
          <button
            type="button"
            v-if="project.Deployed"
            :disabled="dirty"
            @click="run('restart')"
          >
            <RotateCw />重启
          </button>
          <button
            type="button"
            v-if="project.Rollback"
            :disabled="dirty"
            @click="run('rollback')"
          >
            <History />回退到上一版
          </button>
          <hr />
          <button
            type="button"
            v-if="project.Deployed"
            :disabled="dirty"
            @click="run('down')"
          >
            <Eraser />清理容器和网络
          </button>
          <button type="button" :disabled="dirty" @click="run('delete')">
            <Trash2 />删除项目
          </button>
          <button
            type="button"
            :disabled="dirty"
            class="danger"
            @click="run('purge')"
          >
            <Trash2 />彻底删除
          </button>
        </div>
      </div>
    </div>
  </div>
  <div
    class="project-tabs"
    role="tablist"
    aria-label="项目详情"
    @keydown="moveTab"
  >
    <button
      type="button"
      v-for="[id, label] in tabs"
      :key="id"
      :aria-selected="tab === id"
      :aria-controls="panel"
      :id="panel + '-' + id"
      :tabindex="tab === id ? 0 : -1"
      :disabled="busy && (id === 'yaml' || id === 'settings')"
      role="tab"
      @click="select(id)"
    >
      {{ label }}
    </button>
  </div>
</template>
<style scoped>
.project-head,
.name,
.buttons,
.project-tabs {
  display: flex;
  align-items: center;
  gap: 10px;
}
.project-head {
  min-height: 72px;
  padding-block: 12px;
}
.identity {
  min-width: 0;
  flex: 1;
}
.name {
  gap: 8px;
  flex-wrap: wrap;
}
.name h2,
.path {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}
.name h2 {
  font-size: 16px;
}
.path {
  display: block;
  margin-top: 3px;
  font-size: 13px;
  user-select: text;
}
.changed {
  color: var(--warn);
}
.return {
  background: transparent;
  border: 0;
  padding: 6px 0;
  color: var(--muted);
}
.return svg {
  width: 22px;
  height: 22px;
}
.symbol {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  flex: none;
  border-radius: 50%;
  background: var(--tint);
  color: var(--blue);
}
.symbol svg {
  width: 24px;
  height: 24px;
}
.buttons {
  gap: 6px;
}
.buttons button {
  min-height: 34px;
  font-size: 13px;
  gap: 6px;
}
.actions {
  position: relative;
}
.menu {
  position: absolute;
  top: calc(100% + 4px);
  right: 0;
  z-index: 4;
  width: max-content;
  max-height: calc(100dvh - 100px);
  overflow: auto;
  display: grid;
  gap: 2px;
  padding: 5px;
  min-width: 166px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  box-shadow: var(--shadow);
}
.menu button {
  border: 0;
  background: transparent;
  justify-content: start;
  gap: 9px;
  border-radius: 5px;
}
.menu button:hover {
  background: var(--tint);
}
.menu hr {
  border: 0;
  border-top: 1px solid var(--line);
  margin: 3px 0;
}
.danger {
  color: var(--danger);
}
.project-tabs {
  gap: 0;
  border-bottom: 1px solid var(--line);
  margin-bottom: 12px;
}
.project-tabs button {
  border: none;
  border-radius: 0;
  background: transparent;
  font-size: 14px;
  padding: 0 16px;
  height: 46px;
  margin-bottom: -1px;
  border-bottom: 2px solid transparent;
  font-weight: 500;
}
.project-tabs button[aria-selected="true"] {
  color: var(--blue);
  border-color: currentColor;
  font-weight: 600;
}
@media (max-width: 650px) {
  .project-head {
    gap: 6px;
  }
  .symbol {
    display: none;
  }
  .buttons button {
    padding: 5px 8px;
  }
  .project-tabs button {
    padding: 0 9px;
    font-size: 13px;
  }
}
@media (max-width: 460px) {
  .project-head {
    flex-wrap: wrap;
  }
  .identity {
    flex-basis: calc(100% - 40px);
  }
  .buttons {
    margin-left: auto;
  }
  .project-tabs button {
    padding-inline: 4px;
    flex: auto;
    font-size: 12px;
  }
}
</style>
