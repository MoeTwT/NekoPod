<script setup lang="ts">
import { ref, onMounted, onUnmounted } from "vue";
import { LoaderCircle, CircleCheck, CircleAlert, X } from "@lucide/vue";
import { call, useEngine } from "./store";
type Transfer = {
  ID: string;
  Image: string;
  Push?: boolean;
  Digest?: string;
  Error: string;
  Done: boolean;
  Canceled: boolean;
};
const emit = defineEmits<{ local: [] }>();
const store = useEngine();
const job = ref<Transfer>(),
  error = ref(""),
  stopping = ref(false);
let timer: number,
  active = true;
async function poll() {
  try {
    const next: Transfer = await call({
      Action: store.data?.RegistryPush
        ? "image-transfer-status"
        : "image-pull-status",
    });
    if (!active) return;
    const finished = next.Done && !job.value?.Done && job.value?.ID === next.ID;
    if (job.value?.ID !== next.ID) stopping.value = false;
    job.value = next;
    error.value = "";
    if (finished && !next.Canceled && !next.Error) await store.refresh();
  } catch (e) {
    error.value = (e as Error).message;
  }
  if (active && job.value?.ID && !job.value.Done)
    timer = window.setTimeout(poll, 1800);
}
async function cancel() {
  if (!job.value) return;
  stopping.value = true;
  try {
    await call({
      Action: store.data?.RegistryPush
        ? "image-transfer-cancel"
        : "image-pull-cancel",
      Job: job.value.ID,
    });
  } catch (e) {
    error.value = (e as Error).message;
    stopping.value = false;
  }
}
onMounted(poll);
onUnmounted(() => {
  active = false;
  clearTimeout(timer);
});
</script>
<template>
  <div
    v-if="job?.ID"
    class="transfer"
    :class="{
      failed: job.Error || job.Canceled,
      complete: job.Done && !job.Error && !job.Canceled,
    }"
    role="status"
  >
    <LoaderCircle v-if="!job.Done" class="spin" /><CircleAlert
      v-else-if="job.Error || job.Canceled"
    /><CircleCheck v-else class="success" />
    <div class="grow">
      <strong>{{
        job.Done
          ? job.Error ||
            (job.Push
              ? job.Canceled
                ? "已取消推送，请核对远端标签"
                : "推送完成"
              : job.Canceled
                ? "已取消拉取"
                : "拉取完成")
          : stopping
            ? "正在取消…"
            : job.Push
              ? "正在后台推送…"
              : "正在后台拉取…"
      }}</strong><span>{{ job.Image }}</span
      ><code v-if="job.Digest" title="远端清单摘要">{{ job.Digest }}</code>
    </div>
    <button v-if="!job.Done" @click="cancel" :disabled="stopping">
      {{ job.Push ? "取消推送" : "取消拉取" }}
    </button>
    <template v-else
      ><button
        v-if="!job.Push && !job.Error && !job.Canceled"
        @click="emit('local')"
      >
        查看本地镜像</button
      ><button title="隐藏传输结果" @click="job = undefined"><X /></button
    ></template>
  </div>
  <div v-if="error" class="error">
    {{ error }} <button v-if="!job?.ID" @click="poll">重试</button>
  </div>
</template>
<style scoped>
.transfer {
  display: flex;
  align-items: center;
  gap: 10px;
  background: var(--surface, var(--bg));
  border: 1px solid var(--line);
  border-radius: var(--radius, 10px);
  padding: 10px 13px;
  margin: 14px 0 0;
  font-size: 13px;
}
.grow {
  min-width: 0;
  overflow-wrap: anywhere;
}
span {
  margin-left: 9px;
  color: var(--muted);
}
code {
  display: block;
  margin-top: 5px;
  user-select: all;
}
.success {
  color: var(--good);
}

.transfer > svg {
  color: var(--blue);
}
.transfer.complete > svg {
  color: var(--good);
}
.transfer.failed > svg,
.transfer.failed strong {
  color: var(--warn);
}
.transfer button {
  font-size: 13px;
  padding: 6px 9px;
}
.transfer button[title] {
  padding: 5px;
  border-color: transparent;
  background: transparent;
}
@media (max-width: 760px) {
  .transfer {
    flex-wrap: wrap;
  }
  .transfer .grow {
    flex-basis: calc(100% - 32px);
  }
  .transfer span {
    display: block;
    margin: 2px 0 0;
  }
}
</style>
