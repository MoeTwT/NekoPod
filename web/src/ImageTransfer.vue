<script lang="ts">
import type { LayerProgress, Progress } from "./TaskProgress.vue";
export type Transfer = {
  ID: string;
  Image: string;
  ImageID?: string;
  Push?: boolean;
  Digest?: string;
  Error: string;
  Done: boolean;
  Canceled: boolean;
  Progress?: Progress;
};
</script>
<script setup lang="ts">
import {
  computed,
  ref,
  watch,
  onMounted,
  onBeforeUnmount,
  nextTick,
} from "vue";
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  ChevronRight,
  RotateCw,
  X,
} from "@lucide/vue";
import { call, useEngine } from "./store";
const props = defineProps<{
  initial?: Transfer;
  dismissed: string;
  retry: (image: string, id: string) => Promise<void>;
}>();
const emit = defineEmits<{
  dismiss: [id: string];
  busy: [value: boolean];
  visible: [image: string];
}>();
const store = useEngine();
const job = ref<Transfer | undefined>(props.initial),
  error = ref(""),
  actionError = ref(""),
  retrying = ref(false),
  polling = ref(false),
  stopping = ref(false);
const expanded = ref(false);
const log = ref<HTMLElement>();
const progress = computed(() => job.value?.Progress);
const total = computed(() => progress.value?.Total || 0);
const current = computed(() => progress.value?.Current || 0);
function amount(current: number, total: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let unit = 0;
  while (total >= 1024 && unit < units.length - 1) {
    current /= 1024;
    total /= 1024;
    unit++;
  }
  return (
    [current, total].map((n) => n.toFixed(unit ? 1 : 0)).join(" / ") +
    " " +
    units[unit]
  );
}
function percent(current: number, total: number) {
  return Math.min(100, Math.floor((current * 10000) / total) / 100) + "%";
}
function layerStatus(layer: LayerProgress) {
  if (layer.Cached) return "已复用";
  if (layer.Done) return "已完成";
  if (layer.Total) return percent(layer.Current, layer.Total);
  return job.value?.Done ? "未确认" : "传输中";
}
const layers = computed(() => {
  const p = progress.value;
  if (!p) return [];
  if (p.Layers) return p.Layers;
  // Older helpers only emit sanitized stage labels. Never divide the
  // aggregate byte count between layers, or carry events across attempts.
  const seen = new Map<string, LayerProgress>();
  for (const line of p.Logs || []) {
    const label = line.replace(/^\d{2}:\d{2}:\d{2}\s+/, "");
    if (
      /^(连接镜像仓库|读取镜像签名|传输失败，正在重试|切换备用代理)$/.test(
        label,
      )
    ) {
      seen.clear();
      continue;
    }
    const match = /^(?:传输)?镜像层 ([a-f0-9]{12})(?: (已复用|已完成))?$/.exec(
      label,
    );
    if (!match) continue;
    const [, id, status] = match;
    const measured =
      !status && p.Stage === "传输镜像层 " + id && p.Unit === "bytes";
    seen.set(id, {
      Layer: id,
      Current: measured ? current.value : 0,
      Total: measured ? total.value : 0,
      Done: !!status,
      Cached: status === "已复用",
    });
  }
  return Array.from(seen.values());
});
const visible = computed(() => {
  const j = job.value;
  return j?.ID &&
    j.ID !== props.dismissed &&
    (!j.Done || j.Error || j.Canceled || (j.Push && j.Digest))
    ? j.Image
    : "";
});
watch(visible, (image) => emit("visible", image), { immediate: true });
watch(
  () => job.value?.ID,
  () => {
    expanded.value = false;
  },
);
watch(
  () => [expanded.value, progress.value?.Logs],
  () => {
    const el = log.value;
    if (!el || el.scrollHeight - el.scrollTop - el.clientHeight < 16)
      nextTick(() => {
        if (log.value) log.value.scrollTop = log.value.scrollHeight;
      });
  },
);
const title = computed(() => {
  const j = job.value;
  if (!j) return "";
  const action = j.Push ? "推送" : "拉取";
  if (j.Canceled) return j.Push ? "已取消推送，请核对远端标签" : "已取消拉取";
  if (j.Done) return action + (j.Error ? "失败" : "完成");
  if (stopping.value) return "正在取消…";
  if (!total.value) return progress.value?.Stage || "正在" + action;
  const count = progress.value?.MeasuredLayers || 1;
  return (
    (j.Push ? "推送中" : "下载中") +
    " · " +
    (count > 1 ? "已知 " + count + " 层" : "当前层")
  );
});
let timer: number,
  active = true;
async function poll() {
  if (polling.value) return;
  polling.value = true;
  clearTimeout(timer);
  try {
    const next: Transfer = await call({
      Action: store.data?.RegistryPush
        ? "image-transfer-status"
        : "image-pull-status",
    });
    if (!active) return;
    // Refresh after completion even if the pull finished while we were away.
    // A repeated visit should not re-fetch an already synchronized image.
    if (
      next.ID &&
      next.Done &&
      !next.Push &&
      !next.Canceled &&
      !next.Error &&
      (job.value?.ID === next.ID ||
        !next.ImageID ||
        !store.data?.Images?.some(
          (row) => row.Id === next.ImageID && row.Names?.includes(next.Image),
        ))
    ) {
      await store.refresh();
      if (!active) return;
    }
    if (job.value?.ID !== next.ID || next.Done) {
      stopping.value = false;
      actionError.value = "";
    }
    job.value = next;
    error.value = "";
    emit("busy", !!next.ID && !next.Done);
  } catch (e) {
    if (!active) return;
    error.value = (e as Error).message;
  } finally {
    polling.value = false;
  }
  if (active && (error.value || (job.value?.ID && !job.value.Done)))
    timer = window.setTimeout(poll, error.value ? 3000 : 1000);
}
async function cancel() {
  if (!job.value || stopping.value) return;
  const id = job.value.ID;
  stopping.value = true;
  actionError.value = "";
  try {
    await call({
      Action: store.data?.RegistryPush
        ? "image-transfer-cancel"
        : "image-pull-cancel",
      Job: id,
    });
  } catch (e) {
    if (job.value?.ID !== id || job.value.Done) return;
    actionError.value = "取消失败，" + (e as Error).message;
    stopping.value = false;
  }
}
async function retry() {
  const current = job.value;
  if (!current?.Done || current.Push || retrying.value) return;
  retrying.value = true;
  actionError.value = "";
  try {
    await props.retry(current.Image, current.ID);
  } catch (e) {
    if (job.value?.ID === current.ID)
      actionError.value = "重新拉取失败，" + (e as Error).message;
  } finally {
    retrying.value = false;
  }
}
onMounted(() => {
  if (job.value?.ID && !job.value.Done) emit("busy", true);
  poll();
});
onBeforeUnmount(() => {
  emit("visible", "");
  active = false;
  clearTimeout(timer);
  emit("busy", false);
});
</script>
<template>
  <tbody v-if="visible || error" class="transfer">
    <tr v-if="visible && job" :class="{ failed: job.Error || job.Canceled }">
      <td>
        <div class="resource-name">
          <component :is="job.Push ? ArrowUpFromLine : ArrowDownToLine" />
          <div>
            <b :title="job.Image">{{ job.Image }}</b>
            <small v-if="total && progress?.Unit === 'bytes'">{{
              amount(current, total)
            }}</small>
          </div>
        </div>
      </td>
      <td colspan="2">
        <button
          type="button"
          class="trace"
          aria-label="任务日志"
          title="任务日志"
          :aria-expanded="expanded"
          @click="expanded = !expanded"
        >
          <span role="status">{{ title }}</span>
          <strong v-if="total > 0">{{ percent(current, total) }}</strong>
          <ChevronRight />
        </button>
        <progress
          v-if="!job.Done || total > 0"
          aria-label="任务进度"
          :value="total > 0 ? current : undefined"
          :max="total || 1"
        />
      </td>
      <td>
        <div class="ops">
          <button v-if="!job.Done" @click="cancel" :disabled="stopping">
            {{ job.Push ? "取消推送" : "取消拉取" }}
          </button>
          <template v-else>
            <button v-if="!job.Push" @click="retry" :disabled="retrying">
              <RotateCw :class="{ spin: retrying }" />重新拉取
            </button>
            <button
              title="关闭"
              :disabled="retrying"
              @click="emit('dismiss', job.ID)"
            >
              <X />
            </button>
          </template>
        </div>
      </td>
    </tr>
    <tr
      v-if="
        error ||
        (visible && (expanded || actionError || job?.Error || job?.Digest))
      "
      class="extra"
    >
      <td colspan="4">
        <div v-if="error" class="error" role="alert">
          无法获取镜像任务进度，{{ error }}
          <button :disabled="polling" @click="poll">重试</button>
        </div>
        <div v-if="visible && actionError" class="error" role="alert">
          {{ actionError }}
        </div>
        <div v-else-if="visible && job?.Error" role="alert" class="error">
          {{ job.Error }}
        </div>
        <code v-if="visible && job?.Digest" title="远端清单摘要">{{
          job.Digest
        }}</code>
        <ul
          class="layers"
          aria-label="镜像层"
          v-if="visible && expanded && layers.length"
        >
          <li
            v-for="layer in layers"
            :key="layer.Layer"
            :class="{
              complete: layer.Done,
              cached: layer.Cached,
              interrupted: job?.Done && !layer.Done,
            }"
          >
            <code>{{ layer.Layer }}</code>
            <progress
              v-if="layer.Done || layer.Total || !job?.Done"
              :aria-label="'镜像层 ' + layer.Layer"
              :max="layer.Total || 1"
              :value="
                layer.Done
                  ? layer.Total || 1
                  : layer.Total
                    ? layer.Current
                    : undefined
              "
            />
            <span v-else class="empty-track"></span>
            <span class="bytes">{{
              layer.Total && !layer.Cached
                ? amount(layer.Current, layer.Total)
                : ""
            }}</span>
            <span class="state">{{ layerStatus(layer) }}</span>
          </li>
        </ul>
        <pre
          v-if="visible && expanded"
          class="task-log"
          ref="log"
          tabindex="0"
          aria-label="任务日志"
          >{{
            progress?.Logs?.join("\n") || progress?.Stage || "暂无任务日志"
          }}</pre>
      </td>
    </tr>
  </tbody>
</template>
<style scoped>
.transfer {
  background: color-mix(in srgb, var(--tint) 38%, var(--surface));
}
.transfer tr:last-child td {
  border-bottom: 1px solid var(--line);
}
.transfer .resource-name svg,
.trace {
  color: var(--blue);
}
.trace {
  width: 100%;
  justify-content: flex-start;
  border: none;
  background: transparent;
  padding: 2px 0;
  font-size: 12px;
  gap: 5px;
}
.trace span {
  overflow: hidden;
  text-overflow: ellipsis;
}
.trace strong {
  margin-left: auto;
}
.trace svg {
  width: 14px;
  height: 14px;
}
.trace[aria-expanded="true"] svg {
  transform: rotate(90deg);
}
.failed .trace {
  color: var(--warn);
}
.layers {
  container-type: inline-size;
  margin: 0 0 8px;
  padding: 0;
  max-height: clamp(116px, 31vh, 252px);
  overflow-y: auto;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.layers li {
  display: grid;
  grid-template-columns: 96px minmax(24px, 1fr) 148px 60px;
  align-items: center;
  gap: 12px;
  padding: 5px 0;
}
.layers code {
  font:
    12px ui-monospace,
    monospace;
}
.layers .bytes,
.layers .state {
  color: var(--muted);
  text-align: right;
  white-space: nowrap;
}
.layers .state {
  color: var(--bar, var(--blue));
}
.layers .complete {
  --bar: var(--good);
}
.layers .cached {
  --bar: var(--muted);
}
.layers .interrupted,
.failed {
  --bar: var(--warn);
}
.layers progress {
  margin: 0;
}
.empty-track {
  border-top: 1px dashed var(--line);
}
@container (max-width: 440px) {
  .layers li {
    grid-template-columns: 96px minmax(24px, 1fr) 52px;
    gap: 6px;
  }
  .layers .bytes {
    display: none;
  }
}
progress {
  display: block;
  height: 6px;
  border: none;
  border-radius: 4px;
  margin: 4px 0 0;
  background: var(--line);
}
progress::-moz-progress-bar {
  background: var(--bar, #4887e9);
}
progress::-webkit-progress-value {
  background: var(--bar, #4887e9);
}
progress:indeterminate {
  background: linear-gradient(90deg, #4887e9, #4887e9) left / 34% 100% no-repeat
    var(--line);
  animation: pending 1.5s ease-in-out infinite alternate;
}
progress:indeterminate::-webkit-progress-bar {
  background: transparent;
}
@keyframes pending {
  to {
    background-position: right;
  }
}
@media (prefers-reduced-motion: reduce) {
  progress:indeterminate {
    animation: none;
  }
}
.transfer .extra td:last-child {
  text-align: left;
  white-space: normal;
  overflow-wrap: anywhere;
  user-select: text;
}
.task-log {
  margin: 0;
  max-height: 165px;
  background: var(--nav);
  padding: 8px 12px;
  font:
    12px/1.65 ui-monospace,
    monospace;
  white-space: pre-wrap;
  word-break: normal;
  overflow-wrap: anywhere;
  overflow: auto;
}
@media (max-width: 730px) {
  .transfer tr td:first-child {
    grid-column: 1/-1;
  }
  .transfer tr td:nth-child(2) {
    grid-row: 2;
    grid-column: 1;
  }
  .transfer tr td:nth-child(3) {
    grid-row: 2;
    grid-column: 2;
    align-self: center;
    max-width: none;
  }
}
</style>
