<script setup lang="ts">
import { ref, onMounted } from "vue";
import { X, ScrollText } from "@lucide/vue";
import { call, type Row, type ShareMount } from "./store";
const props = defineProps<{ row: Row }>();
const emit = defineEmits<{ close: []; logs: [row: Row] }>();
const dialog = ref<HTMLDialogElement>();
const data = ref<{
  StartedAt: string;
  Restart: string;
  Mounts?: ShareMount[];
}>();
const error = ref("");
onMounted(async () => {
  dialog.value?.showModal();
  try {
    data.value = await call({
      Action: "container-details",
      Target: props.row.Id,
    });
  } catch (e) {
    error.value = (e as Error).message;
  }
});
</script>
<template>
  <dialog ref="dialog" aria-label="容器详情" @cancel.prevent="emit('close')">
    <header>
      <h2>{{ row.Names?.join(", ") || row.Id.slice(0, 12) }}</h2>
      <button title="关闭详情" @click="emit('close')"><X /></button>
    </header>
    <dl>
      <dt>镜像</dt>
      <dd>{{ row.Image }}</dd>
      <dt>状态</dt>
      <dd>{{ row.Status || row.State }}</dd>
      <template v-if="row.Service"
        ><dt>项目服务</dt>
        <dd>{{ row.Service }}</dd></template
      >
      <dt>网络</dt>
      <dd>{{ row.Networks?.join("、") || "—" }}</dd>
      <dt>端口映射</dt>
      <dd>
        <div v-for="p in row.Ports" :key="p.host_port + '/' + p.protocol">
          {{ p.host_ip || "0.0.0.0" }}:{{ p.host_port }} →
          {{ p.container_port }}/{{ p.protocol || "tcp" }}
        </div>
        <span v-if="!row.Ports?.length">未发布</span>
      </dd>
      <template v-if="data">
        <dt>重启策略</dt>
        <dd>{{ data.Restart || "未设置" }}</dd>
        <template v-if="data.StartedAt && !data.StartedAt.startsWith('0001')"
          ><dt>启动时间</dt>
          <dd>{{ new Date(data.StartedAt).toLocaleString() }}</dd></template
        >
        <dt>目录与卷</dt>
        <dd>
          <div v-for="m in data.Mounts" :key="m.Target">
            {{ m.Source }} → {{ m.Target }} · {{ m.Writable ? "读写" : "只读" }}
          </div>
          <span v-if="!data.Mounts?.length">无共享目录或存储卷</span>
        </dd>
      </template>
    </dl>
    <p v-if="error" class="error">{{ error }}</p>
    <p v-else-if="!data">正在读取容器配置…</p>
    <button @click="emit('logs', row)"><ScrollText />查看日志</button>
  </dialog>
</template>
<style scoped>
dialog {
  width: min(580px, 94vw);
  background: var(--bg);
  color: var(--fg);
  border: 1px solid var(--line);
  border-radius: 12px;
  padding: 20px;
  overflow-wrap: anywhere;
}
dialog::backdrop {
  background: #09193140;
}
header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
dl {
  display: grid;
  grid-template-columns: 85px 1fr;
  gap: 12px;
  padding: 14px 0;
  border-block: 1px solid var(--line);
}
dt {
  color: var(--muted);
}
dd {
  margin: 0;
}
</style>
