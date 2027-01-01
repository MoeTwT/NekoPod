<script setup lang="ts">
import { ref, onMounted, onUnmounted } from "vue";
import { LoaderCircle, CircleCheck, CircleAlert, X } from "@lucide/vue";
import { call, useEngine } from "./store";
type Transfer = {
  ID: string;
  Image: string;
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
    const next: Transfer = await call({ Action: "image-pull-status" });
    if (!active) return;
    const finished = next.Done && !job.value?.Done && job.value?.ID === next.ID;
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
    await call({ Action: "image-pull-cancel", Job: job.value.ID });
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
  <div v-if="job?.ID" class="transfer" role="status">
    <LoaderCircle v-if="!job.Done" class="spin" /><CircleAlert
      v-else-if="job.Error || job.Canceled"
    /><CircleCheck v-else class="success" />
    <div class="grow">
      <strong>{{
        job.Done
          ? job.Error || (job.Canceled ? "已取消拉取" : "拉取完成")
          : stopping
            ? "正在取消…"
            : "正在后台拉取…"
      }}</strong><span>{{ job.Image }}</span>
    </div>
    <button v-if="!job.Done" @click="cancel" :disabled="stopping">
      取消拉取
    </button>
    <template v-else
      ><button v-if="!job.Error && !job.Canceled" @click="emit('local')">
        查看本地镜像</button
      ><button title="隐藏拉取结果" @click="job = undefined"><X /></button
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
  background: var(--nav);
  border: 1px solid var(--line);
  border-radius: 8px;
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
.success {
  color: var(--good);
}
</style>
