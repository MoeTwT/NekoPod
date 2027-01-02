<script lang="ts">
export type LayerProgress = {
  Layer: string;
  Current: number;
  Total: number;
  Done: boolean;
  Cached: boolean;
};
export type Progress = {
  Stage: string;
  Logs?: string[] | null;
  Current?: number;
  Total?: number;
  Unit?: string;
  MeasuredLayers?: number;
  Layers?: LayerProgress[];
  Started: number;
  Updated: number;
};
</script>
<script setup lang="ts">
import { computed, ref, watch, nextTick } from "vue";
import {
  ChevronRight,
  CircleAlert,
  CircleCheck,
  LoaderCircle,
  X,
} from "@lucide/vue";

const props = defineProps<{
  title: string;
  subject: string;
  done: boolean;
  progress?: Progress;
  error?: string;
  canceled?: boolean;
}>();
defineEmits<{ dismiss: [] }>();

const now = ref(Math.floor(Date.now() / 1000));
watch(
  () => props.done,
  (done, _, onCleanup) => {
    if (done) return;
    const timer = window.setInterval(() => {
      now.value = Math.floor(Date.now() / 1000);
    }, 1000);
    onCleanup(() => clearInterval(timer));
  },
  { immediate: true },
);
const elapsed = computed(() => {
  const p = props.progress;
  if (!p?.Started) return "";
  const end = props.done && p.Updated ? p.Updated : now.value;
  const seconds = Math.max(0, Math.floor(end - p.Started));
  return Math.floor(seconds / 60) + ":" + String(seconds % 60).padStart(2, "0");
});
const current = computed(() => Math.max(0, props.progress?.Current || 0));
const total = computed(() => props.progress?.Total || 0);
function bytes(n: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let unit = 0;
  while (n >= 1024 && unit < units.length - 1) {
    n /= 1024;
    unit++;
  }
  return n.toFixed(unit ? 1 : 0) + " " + units[unit];
}
const amount = computed(() => {
  const unit = props.progress?.Unit;
  if (unit === "bytes" && (current.value || total.value))
    return (
      bytes(current.value) + (total.value > 0 ? " / " + bytes(total.value) : "")
    );
  if (total.value <= 0) return "";
  return (
    current.value +
    " / " +
    total.value +
    (unit === "layers" ? " 层" : unit === "steps" ? " 步" : "")
  );
});
const percent = computed(() =>
  Math.min(100, Math.floor((100 * current.value) / total.value)),
);

// Follow new lines only while the user is already at the end.
const log = ref<HTMLElement>();
const openInitially = !props.done;
function follow() {
  if (log.value) log.value.scrollTop = log.value.scrollHeight;
}
watch(
  () => props.progress?.Logs,
  () => {
    const el = log.value;
    if (!el || el.scrollHeight - el.clientHeight - el.scrollTop < 16)
      nextTick(follow);
  },
  { immediate: true },
);
</script>
<template>
  <section
    class="task-progress"
    :class="{
      failed: error || canceled,
      complete: done && !error && !canceled,
    }"
    :aria-label="title"
  >
    <div class="task-top">
      <div class="task-title" role="status">
        <LoaderCircle v-if="!done" class="spin" /><CircleAlert
          v-else-if="error || canceled"
        /><CircleCheck v-else />
        <strong>{{ title }}</strong>
        <span class="subject" :title="subject">{{ subject }}</span>
      </div>
      <div class="controls">
        <small v-if="elapsed" :title="done ? '耗时' : '已用时'">{{
          elapsed
        }}</small>
        <slot name="actions" />
        <button
          v-if="done"
          class="dismiss"
          type="button"
          title="隐藏任务结果"
          @click="$emit('dismiss')"
        >
          <X />
        </button>
      </div>
    </div>
    <template v-if="!done">
      <div class="stage" v-if="progress?.Stage || amount">
        <span>{{ progress?.Stage }}</span>
        <span v-if="amount" class="amount"
          >{{ amount }}<b v-if="total > 0">{{ percent }}%</b></span
        >
      </div>
      <progress
        v-if="total > 0"
        aria-label="任务进度"
        :value="current"
        :max="total"
      />
      <div v-else class="unknown"><progress aria-label="任务进度" /></div>
    </template>
    <div v-if="error" class="problem" role="alert">{{ error }}</div>
    <slot />
    <details
      v-if="progress?.Logs?.length"
      :open="openInitially"
      @toggle="follow"
    >
      <summary><ChevronRight />任务日志</summary>
      <pre class="task-log" ref="log" tabindex="0" aria-label="任务日志">{{
        progress.Logs.join("\n")
      }}</pre>
    </details>
  </section>
</template>
<style scoped>
.task-progress {
  min-width: 0;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  margin: 14px 0 0;
  padding: 12px 16px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.task-top,
.task-title,
.controls,
.stage,
summary {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.task-top,
.stage {
  flex-wrap: wrap;
}
.task-title {
  flex: 1 1 250px;
  flex-wrap: wrap;
}
.task-title > svg {
  color: var(--blue);
}
.complete .task-title > svg {
  color: var(--good);
}
.failed .task-title > svg {
  color: var(--warn);
}
.task-title strong {
  white-space: nowrap;
}
.subject {
  flex: 1 1 140px;
  min-width: 0;
  color: var(--muted);
  user-select: text;
}
.controls {
  margin-left: auto;
  flex-wrap: wrap;
}
.controls small {
  margin-right: 3px;
}
.controls :deep(button) {
  font-size: 13px;
  padding: 4px 9px;
}
.controls .dismiss {
  padding: 5px;
  border-color: transparent;
  background: transparent;
  color: var(--muted);
}
.controls .dismiss:hover {
  background: var(--surface-hover);
  color: var(--fg);
}
.stage {
  margin: 9px 0 6px;
  color: var(--muted);
  font-size: 12px;
}
.amount {
  margin-left: auto;
  white-space: nowrap;
}
.amount b {
  color: var(--blue);
  margin-left: 10px;
}
progress {
  display: block;
  margin: 0;
  border: none;
  overflow: hidden;
  border-radius: 4px;
  background: var(--line);
}
progress::-moz-progress-bar {
  background: #4887e9;
}
.unknown {
  position: relative;
  margin-top: 8px;
  overflow: hidden;
  border-radius: 4px;
}
.unknown::after {
  content: "";
  position: absolute;
  inset: 0 auto 0 0;
  width: 32%;
  border-radius: 4px;
  background: #4887e9;
  animation: travel 1.6s ease-in-out infinite alternate;
}
@keyframes travel {
  to {
    transform: translateX(212.5%);
  }
}
@media (prefers-reduced-motion: reduce) {
  .unknown::after {
    animation: none;
    width: 100%;
    background: repeating-linear-gradient(
      120deg,
      transparent 0 5px,
      #4887e9 5px 10px
    );
  }
}
.problem {
  margin-top: 7px;
  color: var(--danger);
}
summary {
  margin: 10px 0 0;
  gap: 4px;
  list-style: none;
  font-size: 12px;
  width: fit-content;
}
summary::-webkit-details-marker {
  display: none;
}
summary svg {
  width: 14px;
  height: 14px;
}
[open] summary svg {
  transform: rotate(90deg);
}
.task-log {
  margin: 6px 0 0;
  max-height: clamp(88px, 18vh, 185px);
  border-radius: 7px;
  scrollbar-gutter: stable;
  background: var(--nav);
  color: var(--fg);
  border: 1px solid var(--line);
  padding: 8px 12px;
  font:
    12px/1.65 ui-monospace,
    monospace;
  word-break: normal;
  overflow-wrap: anywhere;
  user-select: text;
}
</style>
