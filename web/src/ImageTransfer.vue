<script lang="ts">
import type { Progress } from "./TaskProgress.vue";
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
import { computed, ref, onMounted, onUnmounted } from "vue";
import { Plus, RotateCw } from "@lucide/vue";
import { call, useEngine, type Row } from "./store";
import TaskProgress from "./TaskProgress.vue";
const props = defineProps<{ initial?: Transfer }>();
const emit = defineEmits<{
  local: [];
  busy: [value: boolean];
  create: [row: Row];
  retry: [image: string, id: string];
}>();
const store = useEngine();
const job = ref<Transfer | undefined>(props.initial),
  error = ref(""),
  cancelError = ref(""),
  polling = ref(false),
  stopping = ref(false);
const localImage = computed(() => {
  const j = job.value;
  if (!j) return;
  // Tags can move after a pull. Older helpers only returned the reference.
  return store.data?.Images?.find((row) =>
    j.ImageID ? row.Id === j.ImageID : row.Names?.includes(j.Image),
  );
});
const title = computed(() => {
  const j = job.value;
  if (!j) return "";
  const action = j.Push ? "推送" : "拉取";
  if (!j.Done) return stopping.value ? "正在取消…" : "正在" + action;
  if (j.Canceled) return j.Push ? "已取消推送，请核对远端标签" : "已取消拉取";
  return action + (j.Error ? "失败" : "完成");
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
    // A fast pull can finish before the first poll, or while our tab is closed.
    // Sync the image ID before offering the create action in both cases.
    if (next.ID && next.Done && !next.Push && !next.Canceled && !next.Error) {
      await store.refresh();
      if (!active) return;
    }
    if (job.value?.ID !== next.ID || next.Done) {
      stopping.value = false;
      cancelError.value = "";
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
  cancelError.value = "";
  try {
    await call({
      Action: store.data?.RegistryPush
        ? "image-transfer-cancel"
        : "image-pull-cancel",
      Job: id,
    });
  } catch (e) {
    if (job.value?.ID !== id || job.value.Done) return;
    cancelError.value = (e as Error).message;
    stopping.value = false;
  }
}
onMounted(() => {
  if (job.value?.ID && !job.value.Done) emit("busy", true);
  poll();
});
onUnmounted(() => {
  active = false;
  clearTimeout(timer);
  emit("busy", false);
});
</script>
<template>
  <TaskProgress
    v-if="job?.ID"
    :key="job.ID"
    class="transfer"
    :title="title"
    :subject="job.Image"
    :done="job.Done"
    :progress="job.Progress"
    :error="job.Error"
    :canceled="job.Canceled"
    @dismiss="job = undefined"
  >
    <template #actions>
      <button v-if="!job.Done" @click="cancel" :disabled="stopping">
        {{ job.Push ? "取消推送" : "取消拉取" }}
      </button>
      <button
        v-else-if="!job.Push && (job.Error || job.Canceled)"
        @click="emit('retry', job.Image, job.ID)"
      >
        <RotateCw />重新拉取
      </button>
      <template v-else-if="!job.Push">
        <button @click="emit('local')">查看本地镜像</button>
        <button
          v-if="localImage"
          class="primary"
          @click="emit('create', localImage)"
        >
          <Plus />创建容器
        </button>
      </template>
    </template>
    <code v-if="job.Digest" title="远端清单摘要">{{ job.Digest }}</code>
  </TaskProgress>
  <div v-if="error" class="error" role="alert">
    无法获取镜像任务进度，{{ error }}
    <button :disabled="polling" @click="poll">重试</button>
  </div>
  <div v-else-if="cancelError" class="error" role="alert">
    取消失败，{{ cancelError }}
  </div>
</template>
<style scoped>
code {
  display: block;
  margin-top: 6px;
  user-select: all;
}
</style>
