<script setup lang="ts">
import { ref, onMounted } from "vue";
import { Box, X, ScrollText, ArrowRight } from "@lucide/vue";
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
      <Box class="box-icon" />
      <div class="identity">
        <h2>{{ row.Names?.join(", ") || row.Id.slice(0, 12) }}</h2>
        <small v-if="row.Names?.length" :title="row.Id">{{
          row.Id.slice(0, 12)
        }}</small>
      </div>
      <button title="关闭详情" @click="emit('close')"><X /></button>
    </header>
    <dl>
      <dt>镜像</dt>
      <dd>{{ row.Image }}</dd>
      <dt>状态</dt>
      <dd>
        <span class="status" :class="row.State">{{
          row.Status || row.State
        }}</span>
      </dd>
      <template v-if="row.Service"
        ><dt>项目服务</dt>
        <dd>{{ row.Service }}</dd></template
      >
      <dt>网络</dt>
      <dd>{{ row.Networks?.join("、") || "—" }}</dd>
      <dt>端口映射</dt>
      <dd>
        <div
          class="mapping"
          v-for="p in row.Ports"
          :key="p.host_ip + '/' + p.host_port + '/' + p.protocol"
        >
          <code>{{ p.host_ip || "0.0.0.0" }}:{{ p.host_port }}</code>
          <ArrowRight />
          <code>{{ p.container_port }}/{{ p.protocol || "tcp" }}</code>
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
          <div class="mapping" v-for="m in data.Mounts" :key="m.Target">
            <code>{{ m.Source }}</code><ArrowRight /><code>{{ m.Target }}</code>
            <small :class="{ writable: m.Writable }">{{
              m.Writable ? "读写" : "只读"
            }}</small>
          </div>
          <span v-if="!data.Mounts?.length">无挂载</span>
        </dd>
      </template>
    </dl>
    <p v-if="error" class="error">{{ error }}</p>
    <p v-else-if="!data">正在读取容器配置…</p>
    <footer>
      <button @click="emit('logs', row)"><ScrollText />查看日志</button>
    </footer>
  </dialog>
</template>
<style scoped>
dialog {
  width: min(580px, 94vw);
  max-height: 92dvh;
  background: var(--surface);
  color: var(--fg);
  border: 1px solid var(--line);
  border-radius: 13px;
  padding: 0;
  box-shadow: var(--shadow);
  overflow-wrap: anywhere;
}
dialog::backdrop {
  background: #07122280;
}
header,
footer {
  display: flex;
  align-items: center;
  padding: 14px 20px;
}
header {
  border-bottom: 1px solid var(--line);
  gap: 12px;
}
.identity {
  flex: 1;
  min-width: 0;
}
.identity small {
  font:
    12px ui-monospace,
    monospace;
}
.box-icon {
  width: 36px;
  height: 36px;
  padding: 8px;
  color: var(--blue);
  background: var(--tint);
  border-radius: 9px;
}
header button {
  border: none;
  padding: 6px;
  color: var(--muted);
}
footer {
  justify-content: flex-end;
  background: var(--nav);
  border-top: 1px solid var(--line);
}
dl {
  display: grid;
  grid-template-columns: 82px minmax(0, 1fr);
  gap: 14px;
  margin: 0;
  padding: 18px 20px;
  align-items: baseline;
}
dt {
  color: var(--muted);
  font-size: 13px;
}
dd {
  margin: 0;
}
.mapping {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.mapping + .mapping {
  margin-top: 8px;
}
.mapping svg {
  width: 14px;
  height: 14px;
  color: var(--muted);
}
.mapping code {
  font:
    13px/1.6 ui-monospace,
    monospace;
  min-width: 0;
}
.mapping small {
  background: var(--nav);
  padding: 2px 6px;
  border-radius: 5px;
}
.mapping .writable {
  color: var(--warn);
  background: var(--warnbg);
}
dialog p {
  margin: 0 20px 16px;
  font-size: 13px;
}
</style>
